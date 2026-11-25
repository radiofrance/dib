package types

import (
	"context"
	"errors"
	"io"
)

// ErrPodDisrupted is wrapped by build errors when the pod running the build was stopped by the cluster rather than by
// its own workload: eviction, preemption, node shutdown, or deletion by someone else.
var ErrPodDisrupted = errors.New("pod disrupted")

// exitCodePodDisrupted is EX_TEMPFAIL from sysexits.h: the failure is transient, the build can be retried.
const exitCodePodDisrupted = 75

// ExitCode returns the process exit code matching a non-nil error returned by a dib build: 75 (EX_TEMPFAIL) when the
// error wraps ErrPodDisrupted, 1 otherwise. Programs embedding dib can use it to exit like the dib CLI.
func ExitCode(err error) int {
	if errors.Is(err, ErrPodDisrupted) {
		return exitCodePodDisrupted
	}

	return 1
}

const (
	// BackendDocker use "Docker" for building Docker images.
	BackendDocker = "docker"
	// BuildKitBackend use buildkit for building oci images.
	BuildKitBackend = "buildkit"
	// TestRunnerGoss use Goss for testing Docker images.
	TestRunnerGoss = "goss"
)

// ImageBuilder is the interface for building oci images.
type ImageBuilder interface {
	Build(ctx context.Context, opts ImageBuilderOpts) error
}

// ImageBuilderOpts is a set of options to perform oci image build.
type ImageBuilderOpts struct {
	// BuildkitHost is the address of Buildkit host
	BuildkitHost string
	// Path to the build context.
	Context string
	// File is the name of the Dockerfile
	File string
	//  LocalOnly is true if the build context is local and not remote.
	LocalOnly bool
	// Target is the target of the build
	Target string
	// Name of the tags to build, same as passed to the '-t' flag of the docker build command.
	Tags []string
	// Labels a key/value set of labels to add to the image.
	Labels map[string]string
	// BuildArgs a key/value set of build args to pass to the build command.
	BuildArgs map[string]string
	// Push instructs to push to the remote registry after build, or skip it.
	Push bool
	// LogOutput is writer where build logs should be written
	LogOutput io.Writer
	// Progress Set type of progress output (auto, plain, tty). Use plain to show container output
	Progress string
	// Compression set the compression type (uncompressed, gzip, estargz, zstd)
	Compression string
	// Secrets exposes secrets to the build, in the format of the --secret flag of buildctl and docker build,
	// e.g. "id=npmrc,env=NPMRC".
	Secrets []string
	// SSH exposes SSH agent sockets or keys to the build, in the format of the --ssh flag of buildctl and
	// docker build, e.g. "default=/path/to/key".
	SSH []string
}

// ImageTagger is an abstraction for tagging docker images.
type ImageTagger interface {
	Tag(from, to string) error
}

// TestRunner is an interface for dealing with docker tests, such as goss.
type TestRunner interface {
	Name() string
	IsConfigured(opts RunTestOptions) bool

	// RunTest function should execute tests (goss test, etc...).
	// It returns nil if test was successfully executed, an error if any problem occurs
	RunTest(ctx context.Context, opts RunTestOptions) error
}

type RunTestOptions struct {
	ImageName         string
	ImageReference    string
	DockerContextPath string
	BuildkitHost      string
	ReportJunitDir    string
}

// DockerRegistry is an interface for dealing with docker registries.
type DockerRegistry interface {
	RefExists(imageRef string) (bool, error)
}
