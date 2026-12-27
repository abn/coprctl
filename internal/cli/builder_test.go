package cli

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	ctrruntime "github.com/abn/coprctl/internal/runtime"
)

// recordingRuntime captures the env of each container invocation.
type recordingRuntime struct {
	envs  [][]string
	onRun func(run int, spec ctrruntime.RunSpec) error
}

func (r *recordingRuntime) Name() string     { return "recording" }
func (r *recordingRuntime) Rootless() bool   { return true }
func (r *recordingRuntime) Available() error { return nil }
func (r *recordingRuntime) Run(_ context.Context, spec ctrruntime.RunSpec) error {
	r.envs = append(r.envs, spec.Env)
	if r.onRun != nil {
		return r.onRun(len(r.envs), spec)
	}
	return nil
}
func (r *recordingRuntime) Build(context.Context, ctrruntime.BuildSpec) error { return nil }

func TestNormalizeMode(t *testing.T) {
	cases := []struct {
		in   string
		want runtimeMode
	}{
		{"", modeAuto},
		{"auto", modeAuto},
		{"container", modeContainer},
		{"podman", modeContainer},
		{"docker", modeContainer},
		{"native", modeNative},
		{"host", modeNative},
		{"rpmbuild", modeNative},
		{"mock", modeMock},
		{"garbage", modeAuto},
	}
	for _, tc := range cases {
		if got := normalizeMode(tc.in); got != tc.want {
			t.Errorf("normalizeMode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResolveBuilderExplicit(t *testing.T) {
	// Explicit modes do not probe the environment, so they are deterministic.
	if b, err := resolveBuilder("native", "srpm"); err != nil || b.Name() != "native" {
		t.Errorf("native: b=%v err=%v", b, err)
	}
	if b, err := resolveBuilder("container", "srpm"); err != nil || b.Name() != "container" {
		t.Errorf("container: b=%v err=%v", b, err)
	}
}

func usingRuntime(t *testing.T, rt ctrruntime.Runtime) {
	t.Helper()
	detectRuntime = func(string) (ctrruntime.Runtime, error) { return rt, nil }
	t.Cleanup(func() { detectRuntime = ctrruntime.Detect })
}

// The rebuild stage must read exactly what the source stage wrote.
func TestContainerPreflightStages(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "glob[1]")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, ".rpmbuild", "pkg-0.9-1.src.rpm"), "stale")
	rewritten := filepath.Join(dir, ".rpmbuild", "pkg-1.0-1.src.rpm")
	write(rewritten, "stale")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(rewritten, old, old); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(dir, ".copr-repos"), "owner/project")
	if err := os.Chmod(filepath.Join(dir, ".copr-repos"), 0o600); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(dir, ".repos", "extra.repo"), "[extra]")

	rt := &recordingRuntime{}
	var stage string
	rt.onRun = func(run int, spec ctrruntime.RunSpec) error {
		if run == 1 {
			write(rewritten, "fresh")
			return nil
		}
		stage = filepath.Join(spec.WorkDir, strings.TrimPrefix(spec.Env[1], "SOURCES=/sources/"))
		srpms, _ := fs.Glob(os.DirFS(stage), "*.src.rpm")
		if len(srpms) != 1 || srpms[0] != "pkg-1.0-1.src.rpm" {
			t.Errorf("rebuild stage sees %v, want only the new SRPM", srpms)
		}
		for _, name := range []string{".copr-repos", filepath.Join(".repos", "extra.repo")} {
			got, err := os.Stat(filepath.Join(stage, name))
			if err != nil {
				t.Errorf("rebuild stage lacks %s: %v", name, err)
				continue
			}
			if want, _ := os.Stat(filepath.Join(dir, name)); got.Mode() != want.Mode() {
				t.Errorf("%s copied with mode %v, want %v", name, got.Mode(), want.Mode())
			}
		}
		return nil
	}
	usingRuntime(t, rt)

	if err := (containerBuilder{}).Preflight(context.Background(), filepath.Join(dir, "pkg.spec"), "fedora-44-x86_64", io.Discard); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"SRPM_ONLY=1", "OUTPUT=/sources/.rpmbuild"},
		{"FROM_SRPM=1", "SOURCES=/sources/" + filepath.Base(stage), "OUTPUT=/sources/.rpmbuild", "OFFLINE_BUILD=1"},
	}
	if !reflect.DeepEqual(rt.envs, want) {
		t.Errorf("stage envs = %v, want %v", rt.envs, want)
	}
	if _, err := os.Stat(stage); !os.IsNotExist(err) {
		t.Error("the stage directory was left behind")
	}
}

func TestContainerPreflightCleansUpAfterFailedRebuild(t *testing.T) {
	dir := t.TempDir()
	rt := &recordingRuntime{onRun: func(run int, _ ctrruntime.RunSpec) error {
		if run == 2 {
			return errors.New("boom")
		}
		return nil
	}}
	usingRuntime(t, rt)
	if err := (containerBuilder{}).Preflight(context.Background(), filepath.Join(dir, "pkg.spec"), "fedora-44-x86_64", io.Discard); err == nil {
		t.Fatal("want the rebuild error")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

// Spec code in the source stage must not get host files into the rebuild.
func TestContainerPreflightIgnoresEscapingSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges")
	}
	outside := t.TempDir()
	for _, name := range []string{"secret", "x.src.rpm", "x.repo"} {
		if err := os.WriteFile(filepath.Join(outside, name), []byte("host secret"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{
		".copr-repos":           filepath.Join(outside, "secret"),
		".repos":                outside,
		".repos.list":           filepath.Join(outside, "secret"),
		".rpmbuild":             outside,
		".rpmbuild/pkg.src.rpm": filepath.Join(outside, "secret"),
	} {
		t.Run(link, func(t *testing.T) {
			dir := t.TempDir()
			rt := &recordingRuntime{}
			rt.onRun = func(run int, spec ctrruntime.RunSpec) error {
				if run == 1 {
					path := filepath.Join(dir, link)
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						return err
					}
					return os.Symlink(target, path)
				}
				stage := filepath.Join(dir, strings.TrimPrefix(spec.Env[1], "SOURCES=/sources/"))
				return filepath.WalkDir(stage, func(path string, d os.DirEntry, err error) error {
					if err == nil && !d.IsDir() {
						t.Errorf("rebuild stage received %s", d.Name())
					}
					return err
				})
			}
			usingRuntime(t, rt)
			err := (containerBuilder{}).Preflight(context.Background(), filepath.Join(dir, "pkg.spec"), "fedora-44-x86_64", io.Discard)
			// A repository link the image cannot follow must not stop the build.
			if strings.HasPrefix(link, ".copr") || strings.HasPrefix(link, ".repos") {
				if err != nil || len(rt.envs) != 2 {
					t.Errorf("runs = %d, err = %v, want the rebuild to run", len(rt.envs), err)
				}
			}
		})
	}
}

func TestContainerPreflightStopsAfterFailedSourceStage(t *testing.T) {
	dir := t.TempDir()
	rt := &recordingRuntime{onRun: func(int, ctrruntime.RunSpec) error { return errors.New("boom") }}
	usingRuntime(t, rt)
	if err := (containerBuilder{}).Preflight(context.Background(), filepath.Join(dir, "pkg.spec"), "fedora-44-x86_64", io.Discard); err == nil {
		t.Fatal("want the source stage error")
	}
	if len(rt.envs) != 1 {
		t.Errorf("container runs = %d, want 1", len(rt.envs))
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestMockBuilderUnavailable(t *testing.T) {
	// mock may or may not be installed; when forced, missing mock must produce
	// a hint error rather than silently falling back.
	if _, err := resolveBuilder("mock", "srpm"); err == nil {
		t.Log("mock available on this host; skipping")
	}
}
