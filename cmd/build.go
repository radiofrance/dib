package cmd

import (
	"context"
	"fmt"
	"os"
	"path"
	"runtime"
	"slices"
	"strings"

	"github.com/radiofrance/dib/pkg/buildkit"
	"github.com/radiofrance/dib/pkg/dib"
	"github.com/radiofrance/dib/pkg/docker"
	"github.com/radiofrance/dib/pkg/exec"
	"github.com/radiofrance/dib/pkg/executor"
	"github.com/radiofrance/dib/pkg/goss"
	"github.com/radiofrance/dib/pkg/logger"
	"github.com/radiofrance/dib/pkg/preflight"
	"github.com/radiofrance/dib/pkg/ratelimit"
	"github.com/radiofrance/dib/pkg/registry"
	"github.com/radiofrance/dib/pkg/report"
	"github.com/radiofrance/dib/pkg/types"
	"github.com/spf13/cobra"
)

var supportedBackends = []string{
	types.BackendDocker,
	types.BuildKitBackend,
}

var supportedTestsRunners = []string{
	types.TestRunnerGoss,
}

var enabledTestsRunner []string

func buildCommand() *cobra.Command {
	longHelp := `dib build will compute the graph of images, and compare it to the last built state.

For each image, if any file part of its docker context has changed, the image will be rebuilt.
Otherwise, dib will create a new tag based on the previous tag.`
	if runtime.GOOS == "windows" {
		longHelp += "\n"
		longHelp += "WARNING: `dib build` is not supported on Windows yet."
	}

	cmd := &cobra.Command{
		Use:          "build",
		Short:        "Run oci images builds",
		Long:         longHelp,
		RunE:         buildAction,
		SilenceUsage: true,
	}
	cmd.Flags().String("buildkit-host", "",
		"buildkit host address.")
	cmd.Flags().StringP("file", "f", "", "Name of the Dockerfile")
	cmd.Flags().String("target", "",
		"Set the target build stage to build (applies to all Dockerfiles managed by dib)")
	cmd.Flags().String("progress", "auto",
		"Set type of progress output (auto, plain, tty). Use plain to show container output")
	cmd.Flags().String("compression", "",
		"Set the compression type (uncompressed, gzip, estargz, zstd)")
	cmd.Flags().Bool("dry-run", false,
		"Simulate what would happen without actually doing anything dangerous.")
	cmd.Flags().Bool("force-rebuild", false,
		"Forces rebuilding the entire image graph, without regarding if the target version already exists.")
	cmd.Flags().Bool("no-retag", false,
		"Disable re-tagging images after build. "+
			"Note that temporary tags with the \"dev-\" prefix may still be pushed to the registry.")
	cmd.Flags().Bool("no-graph", false,
		"Disable generation of graph during the build process.")
	cmd.Flags().Bool("no-tests", false,
		"Disable execution of tests (unit tests, scans, etc...) after the build.")
	cmd.Flags().StringSlice("include-tests", []string{},
		"List of test runners to exclude during the test phase.")
	cmd.Flags().String("reports-dir", "reports",
		"Path to the directory where the reports are generated.")
	cmd.Flags().Bool("release", false,
		"Enable release mode to tag all images with extra tags found in the `dib.extra-tags` Dockerfile labels.")
	cmd.Flags().Bool("local-only", false,
		"Build Docker images locally. If this flag is not set, the build will be performed in Kubernetes.")
	cmd.Flags().Bool("push", false,
		"Push the images to the registry after building them.")
	cmd.Flags().StringP("backend", "b", types.BuildKitBackend,
		fmt.Sprintf("Build Backend used to run image builds. Supported backends: %v", supportedBackends))
	cmd.Flags().Int("rate-limit", 1,
		"Concurrent number of builds that can run simultaneously")
	cmd.Flags().StringArray("build-arg", []string{},
		"`argument=value` to supply to the builder")
	cmd.Flags().StringArray("secret", []string{},
		"Secret to expose to the build, e.g. id=npmrc,env=NPMRC or id=npmrc,src=/path/to/.npmrc. Can be repeated.")
	cmd.Flags().StringArray("ssh", []string{},
		"SSH agent socket or keys to expose to the build, e.g. default=/path/to/key. Can be repeated.")

	return cmd
}

func buildAction(cmd *cobra.Command, _ []string) error {
	// Bind command flags to viper configuration using snake_case
	bindPFlagsSnakeCase(cmd.Flags())

	opts := dib.BuildOpts{}
	hydrateOptsFromViper(&opts)

	if opts.Backend == types.BuildKitBackend {
		var err error

		opts.BuildkitHost, err = resolveBuildkitHost(cmd, opts.LocalOnly)
		if err != nil {
			return err
		}
	}

	err := doBuild(cmd.Context(), opts, parseBuildArgs(opts.BuildArg))
	if err != nil {
		return fmt.Errorf("build failed: %w", err)
	}

	logger.Infof("Build process completed")

	return nil
}

func doBuild(ctx context.Context, opts dib.BuildOpts, buildArgs map[string]string) error {
	checkRequirements(opts)

	buildPath := path.Join(workingDir, opts.BuildPath)
	logger.Infof("Building images in directory %q", buildPath)

	logger.Debugf("Generate DAG")

	graph, err := dib.GenerateDAG(buildPath, opts.RegistryURL, opts.HashListFilePath, buildArgs)
	if err != nil {
		return fmt.Errorf("cannot generate DAG: %w", err)
	}

	logger.Debugf("Generate DAG -- Done")

	dibBuilder := dib.Builder{
		Version:     version,
		Graph:       graph,
		TestRunners: getTestRunners(opts, workingDir),
		BuildOpts:   opts,
	}

	gcrRegistry, err := registry.NewRegistry(opts.RegistryURL, opts.DryRun)
	if err != nil {
		return fmt.Errorf("cannot connect to registry: %w", err)
	}

	err = dibBuilder.Plan(gcrRegistry)
	if err != nil {
		return fmt.Errorf("cannot plan build: %w", err)
	}

	err = dib.CheckNoLFSPointers(graph)
	if err != nil {
		return fmt.Errorf("cannot build from Git LFS pointers: %w", err)
	}

	shell := exec.NewShellExecutor(workingDir, os.Environ())

	dockerBuilderTagger := docker.NewImageBuilderTagger(shell, opts.DryRun)

	var builder types.ImageBuilder

	switch opts.Backend {
	case types.BackendDocker:
		builder = dockerBuilderTagger
	case types.BuildKitBackend:
		builder, err = newBuildkitBuilder(ctx, opts, shell)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("invalid backend %q: not supported", opts.Backend)
	}

	res := dibBuilder.RebuildGraph(ctx, builder, ratelimit.NewChannelRateLimiter(opts.RateLimit), buildArgs)

	res.Print()

	err = report.Generate(res, dibBuilder.Graph)
	if err != nil {
		return fmt.Errorf("cannot generate report: %w", err)
	}

	err = res.CheckError()
	if err != nil {
		return err
	}

	if opts.NoRetag {
		return nil
	}

	var tagger types.ImageTagger

	if opts.LocalOnly {
		// Currently, completely ignore retagging when using BuildKit backend
		if opts.Backend == types.BuildKitBackend {
			buildctlBinary, err := buildkit.BuildctlBinary()
			if err != nil {
				return err
			}

			workerType, err := buildkit.GetBuildkitWorkerType(buildctlBinary, opts.BuildkitHost, shell)
			if err != nil {
				return fmt.Errorf("failed to detect buildkit worker type: %w", err)
			}

			switch workerType {
			case buildkit.OciExecutorType:
				logger.Warnf("Cannot retag the image with %s worker, please do it manually",
					buildkit.OciExecutorType)
			case buildkit.ContainerdExecutorType:
				logger.Warnf("Retag with %s worker is not yet implemented, please make a manual retag",
					buildkit.ContainerdExecutorType)
			}

			return nil
		}

		tagger = dockerBuilderTagger
	} else {
		tagger = gcrRegistry
	}

	err = dib.Retag(graph, tagger, opts.PlaceholderTag, opts.Release)
	if err != nil {
		return fmt.Errorf("cannot retag images: %w", err)
	}

	return nil
}

// newBuildkitBuilder creates the BuildKit builder.
// buildctl is only required locally: with the Kubernetes executor, it runs inside the BuildKit pods.
func newBuildkitBuilder(ctx context.Context, opts dib.BuildOpts,
	shell executor.ShellExecutor,
) (*buildkit.Builder, error) {
	var buildctlBinary string

	if opts.LocalOnly {
		var err error

		buildctlBinary, err = buildkit.BuildctlBinary()
		if err != nil {
			return nil, fmt.Errorf("cannot find buildctl binary: %w", err)
		}
	}

	builder, err := buildkit.NewBuilder(ctx, opts.Buildkit, shell, buildctlBinary, opts.LocalOnly)
	if err != nil {
		return nil, fmt.Errorf("creating buildkit builder: %w", err)
	}

	return builder, nil
}

// parseBuildArgs converts "key=value" build args to a map. A build arg without a value takes the value of
// the environment variable with the same name, and is ignored if that variable is not set.
func parseBuildArgs(args []string) map[string]string {
	buildArgs := map[string]string{}

	for _, arg := range args {
		key, val, hasVal := strings.Cut(arg, "=")
		if hasVal {
			buildArgs[key] = os.ExpandEnv(val)
		} else {
			// check if the env is set in the local environment and use that value if it is
			if val, present := os.LookupEnv(key); present {
				buildArgs[key] = os.ExpandEnv(val)
			} else {
				// Avoid masking default build arg value from Dockerfile if environment variable is not set
				// https://github.com/moby/moby/issues/24101
				logger.Debugf("ignoring unset build arg %q", key)
				delete(buildArgs, key)
			}
		}
	}

	return buildArgs
}

// resolveBuildkitHost returns the address of the BuildKit host to use.
func resolveBuildkitHost(cmd *cobra.Command, localOnly bool) (string, error) {
	if !localOnly {
		return buildkit.GetRemoteBuildkitHostAddress(buildkit.RemoteUserId), nil
	}

	// Ping the buildkit host to ensure its availability.
	// Based on the ping result, we may override the host (e.g., fallback to default buildkit host).
	return getBuildkitHost(cmd)
}

func getBuildkitHost(cmd *cobra.Command) (string, error) {
	if cmd.Flags().Changed("buildkit-host") || os.Getenv("BUILDKIT_HOST") != "" {
		// If address is explicitly specified, use it.
		var (
			buildkitHost string
			err          error
		)
		if os.Getenv("BUILDKIT_HOST") != "" {
			buildkitHost = os.Getenv("BUILDKIT_HOST")
		} else {
			buildkitHost, err = cmd.Flags().GetString("buildkit-host")
			if err != nil {
				return "", err
			}
		}

		err = buildkit.PingBKDaemon(buildkitHost)
		if err != nil {
			return "", err
		}

		return buildkitHost, nil
	}

	return buildkit.GetBuildkitHostAdress()
}

func checkRequirements(opts dib.BuildOpts) {
	var requiredBinaries []string
	if opts.Backend == types.BackendDocker {
		requiredBinaries = []string{"docker"}
	}

	if !opts.NoTests {
		for _, includedRunner := range opts.IncludeTests {
			if !isTestRunnerEnabled(includedRunner, supportedTestsRunners) {
				logger.Fatalf(
					"invalid test runner provided: %s (available: [%s])",
					includedRunner, strings.Join(supportedTestsRunners, ","))
			}

			enabledTestsRunner = append(enabledTestsRunner, includedRunner)
			if opts.Backend == types.BackendDocker {
				requiredBinaries = append(requiredBinaries, includedRunner)
			}
		}
	}

	preflight.RunPreflightChecks(requiredBinaries)
}

func getTestRunners(opts dib.BuildOpts, workingDir string) []types.TestRunner {
	var testRunners []types.TestRunner

	if !opts.NoTests {
		if isTestRunnerEnabled(types.TestRunnerGoss, enabledTestsRunner) {
			gossRunner, err := goss.CreateTestRunner(opts.Goss, opts.LocalOnly, opts.BuildkitHost, workingDir, opts.Backend)
			if err != nil {
				logger.Fatalf("cannot create goss test runner: %v", err)
			}

			testRunners = append(testRunners, gossRunner)
		}
	}

	return testRunners
}

func isTestRunnerEnabled(runner string, list []string) bool {
	return slices.Contains(list, runner)
}
