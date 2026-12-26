package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abn/coprctl/internal/copr"
)

func isolatedInitApp(t *testing.T) *App {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected HTTP request to Copr: %s %s", r.Method, r.URL.Path)
		http.Error(w, "unexpected request", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	tmp := t.TempDir()
	app := NewApp()
	app.cfgPath = filepath.Join(tmp, "config.toml")
	app.legacy = filepath.Join(tmp, "copr")
	app.client = copr.New(srv.URL, nil)
	return app
}

func setupInitTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitCfg := `[remote "origin"]
	url = https://github.com/example/demo.git
`
	if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte(gitCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	specDir := filepath.Join(dir, "packaging", "rpm")
	if err := os.MkdirAll(specDir, 0o755); err != nil {
		t.Fatal(err)
	}
	spec := "Name: demo\nVersion: @RPM_VERSION@\nRelease: @RPM_RELEASE@%{?dist}\nSummary: Demo app\nLicense: MIT\n"
	if err := os.WriteFile(filepath.Join(specDir, "demo.spec.in"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestInitDryRunWritesNothingAndSkipsApply(t *testing.T) {
	dir := setupInitTestRepo(t)
	app := isolatedInitApp(t)
	cmd := newInitCmd(app)
	var outBuf, errBuf bytes.Buffer
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{
		dir,
		"--owner", "example",
		"--chroot", "fedora-44-x86_64",
		"--dry-run",
		"--output", "json",
	})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("init --dry-run failed: %v\nstdout: %s\nstderr: %s", err, outBuf.String(), errBuf.String())
	}
	var got map[string]any
	if err := json.Unmarshal(outBuf.Bytes(), &got); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, outBuf.String())
	}
	if got["dry_run"] != true {
		t.Errorf("dry_run = %v, want true", got["dry_run"])
	}
	if got["init"] != false {
		t.Errorf("init = %v, want false", got["init"])
	}
	if got["apply"] != true {
		t.Errorf("apply = %v, want true", got["apply"])
	}
	if mc, ok := got["manifest_content"].(string); !ok || !strings.Contains(mc, "owner: example") {
		t.Errorf("manifest_content missing expected owner: %v", got["manifest_content"])
	}
	if mk, ok := got["makefile_content"].(string); !ok || !strings.Contains(mk, "srpm:") {
		t.Errorf("makefile_content missing srpm target: %v", got["makefile_content"])
	}
	if mkStatus, ok := got["makefile"].(string); !ok || !strings.HasPrefix(mkStatus, "would-write:") {
		t.Errorf("makefile = %v, want would-write:...", got["makefile"])
	}
	if _, err := os.Stat(filepath.Join(dir, "copr.yaml")); !os.IsNotExist(err) {
		t.Errorf("copr.yaml must not be written on --dry-run")
	}
	if _, err := os.Stat(filepath.Join(dir, ".copr", "Makefile")); !os.IsNotExist(err) {
		t.Errorf(".copr/Makefile must not be written on --dry-run")
	}
}

func TestInitDryRunNoApplyAndExistingMakefile(t *testing.T) {
	dir := setupInitTestRepo(t)
	if err := os.MkdirAll(filepath.Join(dir, ".copr"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".copr", "Makefile"), []byte("srpm:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := isolatedInitApp(t)
	cmd := newInitCmd(app)
	var outBuf, errBuf bytes.Buffer
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{
		dir,
		"--owner", "example",
		"--chroot", "fedora-44-x86_64",
		"--dry-run",
		"--no-apply",
		"--output", "json",
	})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("init --dry-run --no-apply failed: %v\nstdout: %s\nstderr: %s", err, outBuf.String(), errBuf.String())
	}
	var got map[string]any
	if err := json.Unmarshal(outBuf.Bytes(), &got); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, outBuf.String())
	}
	if got["apply"] != false {
		t.Errorf("apply = %v, want false", got["apply"])
	}
	if mkStatus, ok := got["makefile"].(string); !ok || !strings.HasPrefix(mkStatus, "exists:") {
		t.Errorf("makefile = %v, want exists:...", got["makefile"])
	}
	if _, present := got["makefile_content"]; present {
		t.Errorf("makefile_content should be omitted when .copr/Makefile already exists")
	}
}

func TestInitDryRunHumanOutput(t *testing.T) {
	dir := setupInitTestRepo(t)
	app := isolatedInitApp(t)
	cmd := newInitCmd(app)
	var outBuf, errBuf bytes.Buffer
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{
		dir,
		"--owner", "example",
		"--chroot", "fedora-44-x86_64",
		"--dry-run",
		"--output", "table",
	})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("init --dry-run --output table failed: %v\nstdout: %s\nstderr: %s", err, outBuf.String(), errBuf.String())
	}
	out := outBuf.String()
	if !strings.Contains(out, "dry run:") || !strings.Contains(out, "\tset -eu;") {
		t.Errorf("human dry-run output should preserve raw makefile recipe tabs, got:\n%s", out)
	}
}

func TestInitNoApplyWritesLocalFilesOnly(t *testing.T) {
	dir := setupInitTestRepo(t)
	app := isolatedInitApp(t)
	cmd := newInitCmd(app)
	var outBuf, errBuf bytes.Buffer
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{
		dir,
		"--owner", "example",
		"--chroot", "fedora-44-x86_64",
		"--no-apply",
		"--yes",
		"--output", "json",
	})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("init --no-apply --yes failed: %v\nstdout: %s\nstderr: %s", err, outBuf.String(), errBuf.String())
	}
	var got map[string]any
	if err := json.Unmarshal(outBuf.Bytes(), &got); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, outBuf.String())
	}
	if got["init"] != true {
		t.Errorf("init = %v, want true", got["init"])
	}
	if got["applied"] != false {
		t.Errorf("applied = %v, want false", got["applied"])
	}
	manifestBytes, err := os.ReadFile(filepath.Join(dir, "copr.yaml"))
	if err != nil {
		t.Fatalf("expected copr.yaml to be written: %v", err)
	}
	if !strings.Contains(string(manifestBytes), "owner: example") {
		t.Errorf("copr.yaml missing owner: %s", manifestBytes)
	}
	makefileBytes, err := os.ReadFile(filepath.Join(dir, ".copr", "Makefile"))
	if err != nil {
		t.Fatalf("expected .copr/Makefile to be written: %v", err)
	}
	if !strings.Contains(string(makefileBytes), "srpm:") {
		t.Errorf(".copr/Makefile missing srpm target: %s", makefileBytes)
	}
}

func TestInitRequiresYesWithoutDryRun(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{
			name: "default",
			args: []string{"--owner", "example", "--chroot", "fedora-44-x86_64"},
			want: "--yes is required to write files and create the project non-interactively",
		},
		{
			name: "no-apply",
			args: []string{"--owner", "example", "--chroot", "fedora-44-x86_64", "--no-apply"},
			want: "--yes is required to write files non-interactively",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := setupInitTestRepo(t)
			app := isolatedInitApp(t)
			cmd := newInitCmd(app)
			var outBuf, errBuf bytes.Buffer
			cmd.SetOut(&outBuf)
			cmd.SetErr(&errBuf)
			cmd.SetArgs(append([]string{dir}, tc.args...))
			err := cmd.Execute()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "copr.yaml")); !os.IsNotExist(statErr) {
				t.Errorf("copr.yaml must not be written without --yes")
			}
			if _, statErr := os.Stat(filepath.Join(dir, ".copr", "Makefile")); !os.IsNotExist(statErr) {
				t.Errorf(".copr/Makefile must not be written without --yes")
			}
		})
	}
}
