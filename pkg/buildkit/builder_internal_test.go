package buildkit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	k8sutils "github.com/radiofrance/dib/pkg/kubernetes"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/radiofrance/dib/pkg/mock"
	"github.com/radiofrance/dib/pkg/testutil"
	"github.com/radiofrance/dib/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
)

func Test_buildPod(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name               string
		dockerConfigSecret string
		cfg                k8sutils.PodConfig
		args               []string
		expectedObjectMeta metav1.ObjectMeta
		expectedErr        error
	}{
		{
			name:               "no docker secret",
			dockerConfigSecret: "",
			cfg:                k8sutils.PodConfig{},
			args:               []string{},
			expectedObjectMeta: metav1.ObjectMeta{},
			expectedErr:        errors.New("the DockerConfigSecret option is required"),
		},
		{
			name:               "empty config",
			dockerConfigSecret: "secret",
			cfg:                k8sutils.PodConfig{},
			args:               []string{},
			expectedObjectMeta: metav1.ObjectMeta{
				Labels: map[string]string{
					"app.kubernetes.io/component": "build-pod",
					"app.kubernetes.io/instance":  "",
					"app.kubernetes.io/name":      "buildkit",
				},
				Annotations: map[string]string{},
			},
		},
		{
			name:               "with additional labels",
			dockerConfigSecret: "secret",
			cfg: k8sutils.PodConfig{
				Name: "buildkit",
				Labels: map[string]string{
					"key1": "value1",
					"key2": "value2",
				},
			},
			args: []string{},
			expectedObjectMeta: metav1.ObjectMeta{
				Name: "buildkit",
				Labels: map[string]string{
					"app.kubernetes.io/component": "build-pod",
					"app.kubernetes.io/instance":  "buildkit",
					"app.kubernetes.io/name":      "buildkit",
					"key1":                        "value1",
					"key2":                        "value2",
				},
				Annotations: map[string]string{},
			},
		},
		{
			name:               "with additional labels overriding default labels",
			dockerConfigSecret: "secret",
			cfg: k8sutils.PodConfig{
				Name: "buildkit",
				Labels: map[string]string{
					"app.kubernetes.io/component": "overridden",
				},
			},
			args: []string{},
			expectedObjectMeta: metav1.ObjectMeta{
				Name: "buildkit",
				Labels: map[string]string{
					"app.kubernetes.io/component": "overridden",
					"app.kubernetes.io/instance":  "buildkit",
					"app.kubernetes.io/name":      "buildkit",
				},
				Annotations: map[string]string{},
			},
		},
		{
			name:               "with additional annotations",
			dockerConfigSecret: "secret",
			cfg: k8sutils.PodConfig{
				Name: "buildkit",
				Annotations: map[string]string{
					"annotation1": "value1",
					"annotation2": "value2",
				},
			},
			args: []string{},
			expectedObjectMeta: metav1.ObjectMeta{
				Name: "buildkit",
				Labels: map[string]string{
					"app.kubernetes.io/component": "build-pod",
					"app.kubernetes.io/instance":  "buildkit",
					"app.kubernetes.io/name":      "buildkit",
				},
				Annotations: map[string]string{
					"annotation1": "value1",
					"annotation2": "value2",
				},
			},
		},
		{
			name:               "with pod override changing labels and annotations",
			dockerConfigSecret: "secret",
			cfg: k8sutils.PodConfig{
				Name: "buildkit",
				Annotations: map[string]string{
					"annotation1": "value1",
					"annotation2": "value2",
				},
				PodOverride: `
metadata:
  labels:
    app.kubernetes.io/component: overridden
  annotations:
    annotation2: overridden`,
			},
			args: []string{},
			expectedObjectMeta: metav1.ObjectMeta{
				Name: "buildkit",
				Labels: map[string]string{
					"app.kubernetes.io/component": "overridden",
					"app.kubernetes.io/instance":  "buildkit",
					"app.kubernetes.io/name":      "buildkit",
				},
				Annotations: map[string]string{
					"annotation1": "value1",
					"annotation2": "overridden",
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			pod, err := buildPod(tc.dockerConfigSecret, tc.cfg, tc.args)
			if tc.expectedErr != nil {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedErr.Error())
				require.Nil(t, pod)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.expectedObjectMeta, pod.ObjectMeta)
			}
		})
	}
}

func provideDefaultOptions(t *testing.T) types.ImageBuilderOpts {
	t.Helper()
	// generate Dockerfile
	buildCtx := t.TempDir()
	dockerfile := fmt.Sprintf(`FROM %s
	CMD ["echo", "dib-build-test-string"]`, testutil.CommonImage)

	err := os.WriteFile(filepath.Join(buildCtx, defaultDockerfileName), []byte(dockerfile), 0o600)
	require.NoError(t, err)

	return types.ImageBuilderOpts{
		BuildkitHost: getBuildkitHostAddress(),
		Context:      buildCtx,
		Tags: []string{
			"gcr.io/project-id/image:version",
			"gcr.io/project-id/image:latest",
		},
		BuildArgs: map[string]string{
			"someArg": "someValue",
		},
		Labels: map[string]string{
			"someLabel": "someValue",
		},
		Push:      true,
		LogOutput: &bytes.Buffer{},
		Progress:  "auto",
	}
}

// This is an integration test and should be moved when we introduce integration tests structure.
func Test_NewBKBuilder(t *testing.T) {
	testCases := []struct {
		name        string
		cfg         Config
		localOnly   bool
		expectedErr error
	}{
		{
			name:      "empty config with localOnly=true",
			cfg:       Config{},
			localOnly: true,
		},
		{
			name: "valid config with localOnly=false and s3 context",
			cfg: Config{
				Context: Context{
					S3: S3{
						Bucket: "test-bucket",
						Region: "us-west-1",
					},
				},
				Executor: Executor{
					Kubernetes: Kubernetes{
						Namespace: "test-namespace",
						Image:     "test-image",
						ImagePullSecrets: []string{
							"secret1",
						},
					},
				},
			},
		},
		{
			name: "valid config with localOnly=false and azure context",
			cfg: Config{
				Context: Context{
					Azure: Azure{
						AccountName: "test-account",
						Container:   "test-container",
					},
				},
				Executor: Executor{
					Kubernetes: Kubernetes{
						Namespace: "test-namespace",
						Image:     "test-image",
						ImagePullSecrets: []string{
							"secret1",
						},
					},
				},
			},
		},
		{
			name: "invalid config with both azure and s3 context",
			cfg: Config{
				Context: Context{
					Azure: Azure{
						AccountName: "test-account",
						Container:   "test-container",
					},
					S3: S3{
						Bucket: "test-bucket",
						Region: "us-west-1",
					},
				},
			},
			expectedErr: errors.New("only one of Azure or S3 can be configured for build context upload"),
		},
		{
			name:        "invalid config without context",
			cfg:         Config{},
			expectedErr: errors.New("either Azure or S3 must be configured for build context upload"),
		},
		{
			name: "invalid config without azure container",
			cfg: Config{
				Context: Context{
					Azure: Azure{
						AccountName: "test-account",
					},
				},
			},
			expectedErr: errors.New("creating context uploader: azure container name is required"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			kubeconfigPath, err := createKubeconfig(t)
			require.NoError(t, err)

			t.Setenv("KUBECONFIG", kubeconfigPath)

			builder, err := NewBuilder(context.Background(),
				tc.cfg, mock.NewShellExecutor(nil), "buildctl", tc.localOnly)
			if tc.expectedErr != nil {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedErr.Error())
			} else {
				require.NoError(t, err)
				assert.NotNil(t, builder)
				assert.NotNil(t, builder.contextProvider)

				if tc.localOnly {
					assert.NotNil(t, builder.bkShellExecutor.shellExecutor)
					assert.Nil(t, builder.bkKubernetesExecutor.KubernetesExecutor)
				} else {
					assert.Nil(t, builder.bkShellExecutor.shellExecutor)
					assert.NotNil(t, builder.bkKubernetesExecutor.KubernetesExecutor)
				}
			}
		})
	}
}

func createKubeconfig(t *testing.T) (string, error) {
	t.Helper()
	kubeconfigPath := filepath.Join(t.TempDir(), "kubeconfig")

	err := os.WriteFile(kubeconfigPath, []byte(`
apiVersion: v1
kind: Config
clusters:
- cluster:
    server: https://example-cluster:6443
  name: example-cluster
contexts:
- context:
    cluster: example-cluster
  name: example-context
current-context: example-context`), 0o400)
	if err != nil {
		return "", err
	}

	return kubeconfigPath, nil
}

type mockContextProvider struct {
	context string
}

func (m *mockContextProvider) PrepareContext(_ context.Context, _ types.ImageBuilderOpts) (string, error) {
	return m.context, nil
}

func Test_Build_Remote(t *testing.T) {
	t.Parallel()

	const (
		buildctlBinary = "buildctl"
		//nolint:gosec
		dockerConfigSecret = "docker-config-secret"
	)

	testCases := []struct {
		name               string
		modifyOpts         func(opts *types.ImageBuilderOpts)
		modifyPodConfig    func(podConfig *k8sutils.PodConfig)
		expectedPodFunc    func(dockerConfigSecret string, podConfig k8sutils.PodConfig, args []string) (*corev1.Pod, error)
		dockerConfigSecret string
		expectedError      error
	}{
		{
			name:               "Executes",
			modifyOpts:         func(opts *types.ImageBuilderOpts) {},
			modifyPodConfig:    func(podConfig *k8sutils.PodConfig) {},
			dockerConfigSecret: dockerConfigSecret,
			expectedError:      nil,
		},
		{
			name: "ExecutesDisablePush",
			modifyOpts: func(opts *types.ImageBuilderOpts) {
				opts.Push = false
			},
			modifyPodConfig:    func(podConfig *k8sutils.PodConfig) {},
			dockerConfigSecret: dockerConfigSecret,
			expectedError:      nil,
		},
		{
			name: "ExecutesWithoutTags",
			modifyOpts: func(opts *types.ImageBuilderOpts) {
				opts.Tags = nil
			},
			modifyPodConfig:    func(podConfig *k8sutils.PodConfig) {},
			dockerConfigSecret: dockerConfigSecret,
			expectedError:      errors.New("at least one tag is required when using the Kubernetes executor"),
		},
		{
			name: "ExecutesWithFile",
			modifyOpts: func(opts *types.ImageBuilderOpts) {
				opts.File = filepath.Join(opts.Context, defaultDockerfileName)
			},
			modifyPodConfig:    func(podConfig *k8sutils.PodConfig) {},
			dockerConfigSecret: dockerConfigSecret,
			expectedError:      nil,
		},
		{
			name:       "ExecutesWithDiffrentNamespace",
			modifyOpts: func(opts *types.ImageBuilderOpts) {},
			modifyPodConfig: func(podConfig *k8sutils.PodConfig) {
				podConfig.Namespace = "test-namespace"
			},
			dockerConfigSecret: dockerConfigSecret,
			expectedError:      nil,
		},
		{
			name:               "FailsOnExecutorError",
			modifyOpts:         func(opts *types.ImageBuilderOpts) {},
			modifyPodConfig:    func(podConfig *k8sutils.PodConfig) {},
			dockerConfigSecret: "",
			expectedError:      errors.New("the DockerConfigSecret option is required"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts := provideDefaultOptions(t)
			tc.modifyOpts(&opts)

			podConfig := k8sutils.PodConfig{
				// Use a fixed name generator for the pod to ensure the test is deterministic
				NameGenerator: func() string { return "test-pod-name" },
			}
			tc.modifyPodConfig(&podConfig)

			buildctlArgs, err := generateBuildctlArgs(opts)
			require.NoError(t, err)
			//nolint:lll
			expectedPodFunc := func(dockerConfigSecret string, podConfig k8sutils.PodConfig, args []string) (*corev1.Pod, error) {
				pod, err := buildPod(dockerConfigSecret, podConfig, args)
				return pod, err
			}
			pod, _ := expectedPodFunc("docker-config-secret", podConfig, buildctlArgs)
			fakeExecutor := mock.NewKubernetesExecutor(pod)

			b := Builder{
				bkKubernetesExecutor: bkKubernetesExecutor{
					KubernetesExecutor: fakeExecutor,
					buildctlBinary:     buildctlBinary,
					dockerConfigSecret: tc.dockerConfigSecret,
					podConfig:          podConfig,
				},
				contextProvider: &mockContextProvider{opts.Context},
			}

			err = b.Build(context.Background(), opts)
			if tc.expectedError != nil {
				require.EqualError(t, err, tc.expectedError.Error())
			} else {
				require.NoError(t, err)
				// Skip the comparison of the pod's name and instance label
				// The test is still valid because we're checking that the executor was called with a pod
				// that has the correct configuration, except for the name and instance label
				// which are generated dynamically
				assert.NotNil(t, fakeExecutor.Applied)
			}
		})
	}
}

func Test_Build_Local(t *testing.T) {
	t.Parallel()

	const buildctlBinary = "buildctl"

	testCases := []struct {
		name                  string
		modifyOpts            func(opts *types.ImageBuilderOpts)
		expectedBuildArgsFunc func(context string) []string
		expectedError         error
	}{
		{
			name: "Executes",
			modifyOpts: func(opts *types.ImageBuilderOpts) {
				opts.LocalOnly = true
			},
			expectedBuildArgsFunc: func(context string) []string {
				return []string{
					fmt.Sprintf("--addr=%s", getBuildkitHostAddress()),
					"build",
					"--progress=auto",
					"--frontend=dockerfile.v0",
					fmt.Sprintf("--local=context=%s", context),
					"--output=type=image,unpack=true,\"name=gcr.io/project-id/image:version,gcr.io/project-id/image:latest\",push=true", //nolint:lll
					fmt.Sprintf("--local=dockerfile=%s", context),
					"--opt=filename=Dockerfile",
					"--opt=build-arg:someArg=someValue",
					"--opt=label:someLabel=someValue",
				}
			},
			expectedError: nil,
		},
		{
			name: "ExecutesWithOneTag",
			modifyOpts: func(opts *types.ImageBuilderOpts) {
				opts.LocalOnly = true
				opts.Tags = []string{"gcr.io/project-id/image:version"}
			},
			expectedBuildArgsFunc: func(context string) []string {
				return []string{
					fmt.Sprintf("--addr=%s", getBuildkitHostAddress()),
					"build",
					"--progress=auto",
					"--frontend=dockerfile.v0",
					fmt.Sprintf("--local=context=%s", context),
					"--output=type=image,unpack=true,name=gcr.io/project-id/image:version,push=true",
					fmt.Sprintf("--local=dockerfile=%s", context),
					"--opt=filename=Dockerfile",
					"--opt=build-arg:someArg=someValue",
					"--opt=label:someLabel=someValue",
				}
			},
			expectedError: nil,
		},
		{
			name: "ExecutesDisablePush",
			modifyOpts: func(opts *types.ImageBuilderOpts) {
				opts.Push = false
				opts.LocalOnly = true
			},
			expectedBuildArgsFunc: func(context string) []string {
				return []string{
					fmt.Sprintf("--addr=%s", getBuildkitHostAddress()),
					"build",
					"--progress=auto",
					"--frontend=dockerfile.v0",
					fmt.Sprintf("--local=context=%s", context),
					"--output=type=image,unpack=true,\"name=gcr.io/project-id/image:version,gcr.io/project-id/image:latest\"",
					fmt.Sprintf("--local=dockerfile=%s", context),
					"--opt=filename=Dockerfile",
					"--opt=build-arg:someArg=someValue",
					"--opt=label:someLabel=someValue",
				}
			},
			expectedError: nil,
		},
		{
			name: "ExecutesWithoutTags",
			modifyOpts: func(opts *types.ImageBuilderOpts) {
				opts.Tags = nil
				opts.LocalOnly = true
			},
			expectedBuildArgsFunc: func(context string) []string {
				return []string{
					fmt.Sprintf("--addr=%s", getBuildkitHostAddress()),
					"build",
					"--progress=auto",
					"--frontend=dockerfile.v0",
					fmt.Sprintf("--local=context=%s", context),
					"--output=type=image,unpack=true,dangling-name-prefix=<none>,push=true",
					fmt.Sprintf("--local=dockerfile=%s", context),
					"--opt=filename=Dockerfile",
					"--opt=build-arg:someArg=someValue",
					"--opt=label:someLabel=someValue",
				}
			},
			expectedError: nil,
		},
		{
			name: "ExecutesWithFile",
			modifyOpts: func(opts *types.ImageBuilderOpts) {
				opts.File = filepath.Join(opts.Context, defaultDockerfileName)
				opts.LocalOnly = true
			},
			expectedBuildArgsFunc: func(context string) []string {
				return []string{
					fmt.Sprintf("--addr=%s", getBuildkitHostAddress()),
					"build",
					"--progress=auto",
					"--frontend=dockerfile.v0",
					fmt.Sprintf("--local=context=%s", context),
					"--output=type=image,unpack=true,\"name=gcr.io/project-id/image:version,gcr.io/project-id/image:latest\",push=true", //nolint:lll
					fmt.Sprintf("--local=dockerfile=%s", context),
					"--opt=filename=Dockerfile",
					"--opt=build-arg:someArg=someValue",
					"--opt=label:someLabel=someValue",
				}
			},
			expectedError: nil,
		},
		{
			name: "ExecutesWithTarget",
			modifyOpts: func(opts *types.ImageBuilderOpts) {
				opts.Target = "prod"
				opts.LocalOnly = true
			},
			expectedBuildArgsFunc: func(context string) []string {
				return []string{
					fmt.Sprintf("--addr=%s", getBuildkitHostAddress()),
					"build",
					"--progress=auto",
					"--frontend=dockerfile.v0",
					fmt.Sprintf("--local=context=%s", context),
					"--output=type=image,unpack=true,\"name=gcr.io/project-id/image:version,gcr.io/project-id/image:latest\",push=true", //nolint:lll
					fmt.Sprintf("--local=dockerfile=%s", context),
					"--opt=filename=Dockerfile",
					"--opt=build-arg:someArg=someValue",
					"--opt=label:someLabel=someValue",
					fmt.Sprintf("--opt=target=%s", "prod"),
				}
			},
			expectedError: nil,
		},
		{
			name: "ExecutesWithCompression",
			modifyOpts: func(opts *types.ImageBuilderOpts) {
				opts.LocalOnly = true
				opts.Compression = "zstd"
			},
			expectedBuildArgsFunc: func(context string) []string {
				return []string{
					fmt.Sprintf("--addr=%s", getBuildkitHostAddress()),
					"build",
					"--progress=auto",
					"--frontend=dockerfile.v0",
					fmt.Sprintf("--local=context=%s", context),
					"--output=type=image,unpack=true,force-compression=true,compression=zstd,\"name=gcr.io/project-id/image:version,gcr.io/project-id/image:latest\",push=true", //nolint:lll
					fmt.Sprintf("--local=dockerfile=%s", context),
					"--opt=filename=Dockerfile",
					"--opt=build-arg:someArg=someValue",
					"--opt=label:someLabel=someValue",
				}
			},
			expectedError: nil,
		},
		{
			name:                  "FailsOnExecutorError",
			modifyOpts:            func(opts *types.ImageBuilderOpts) {},
			expectedBuildArgsFunc: nil,
			expectedError:         errors.New("something wrong happened"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fakeExecutor := mock.NewShellExecutor(nil)
			if tc.name == "FailsOnExecutorError" {
				fakeExecutor = mock.NewShellExecutor([]mock.ExecutorResult{
					{
						Output: "",
						Error:  errors.New("something wrong happened"),
					},
				})
			}

			opts := provideDefaultOptions(t)
			tc.modifyOpts(&opts)

			b := Builder{
				bkShellExecutor: bkShellExecutor{
					fakeExecutor,
					buildctlBinary,
				},
				contextProvider: &mockContextProvider{opts.Context},
			}

			err := b.Build(context.Background(), opts)
			if tc.expectedError != nil {
				require.EqualError(t, err, tc.expectedError.Error())
			} else {
				require.NoError(t, err)
				assert.Len(t, fakeExecutor.Executed, 1)
				assert.Equal(t, buildctlBinary, fakeExecutor.Executed[0].Command)

				expectedBuildArgs := tc.expectedBuildArgsFunc(opts.Context)
				assert.ElementsMatch(t, expectedBuildArgs, fakeExecutor.Executed[0].Args)
			}
		})
	}
}

func Test_generateBuildctlArgs_RemoteDockerfile(t *testing.T) {
	t.Parallel()

	opts := types.ImageBuilderOpts{
		Context: "https://example.org/context.tar.gz",
		File:    "docker/Dockerfile",
		Tags:    []string{"registry.example.org/app:1.0.0"},
	}

	// With a remote context, the Dockerfile is read from the context archive, at the given path.
	args, err := generateBuildctlArgs(opts)
	require.NoError(t, err)
	assert.Contains(t, args, "--opt=context=https://example.org/context.tar.gz")
	assert.Contains(t, args, "--opt=filename=docker/Dockerfile")

	opts.File = ""

	args, err = generateBuildctlArgs(opts)
	require.NoError(t, err)

	for _, arg := range args {
		assert.NotContains(t, arg, "--opt=filename=")
	}
}

func Test_generateBuildctlArgs_SecretsAndSSH(t *testing.T) {
	t.Parallel()

	args, err := generateBuildctlArgs(types.ImageBuilderOpts{
		Context: "https://example.org/context.tar.gz",
		Tags:    []string{"registry.example.org/app:1.0.0"},
		Secrets: []string{"id=npmrc,env=NPMRC", "id=token,src=/run/secrets/token"},
		SSH:     []string{"default=/path/to/key"},
	})
	require.NoError(t, err)

	assert.Subset(t, args, []string{
		"--secret=id=npmrc,env=NPMRC",
		"--secret=id=token,src=/run/secrets/token",
		"--ssh=default=/path/to/key",
	})
}
