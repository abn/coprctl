package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/abn/coprctl/internal/copr"
	"github.com/abn/coprctl/internal/ref"
)

func TestCustomSourceSendsScriptBody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "build.sh")
	const body = "#!/bin/sh\necho hi\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	s := sourceFlags{sourceType: "custom", script: path}
	_, m, err := s.sourceMap()
	if err != nil {
		t.Fatal(err)
	}
	if m["script"] != body {
		t.Errorf("script = %q, want the file content", m["script"])
	}
	s.script = path + ".missing"
	if _, _, err := s.sourceMap(); err == nil {
		t.Error("expected an error for a missing script")
	}
}

func TestPyPIPythonVersionsSplit(t *testing.T) {
	s := sourceFlags{sourceType: "pypi", pypiName: "x", pythonVersions: "3, 2"}
	_, m, err := s.sourceMap()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"3", "2"}; !reflect.DeepEqual(m["python_versions"], want) {
		t.Errorf("python_versions = %v, want %v", m["python_versions"], want)
	}
}

// The server keeps the stored source on edit, so replaying it is redundant and
// harmful: a stored DistGit clone_url comes back as an override.
func TestEnableAutoRebuildKeepsStoredSource(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		w.Write([]byte("{}"))
	}))
	defer srv.Close()
	app := NewApp()
	app.client = copr.New(srv.URL, nil)
	cmd := newBuildCmd(app)
	cmd.SetErr(io.Discard)
	cmd.SetContext(context.Background())
	var pkgs []copr.Package
	if err := json.Unmarshal([]byte(`[
		{"name": "svn", "source_type": "scm", "source_dict": {"type": "svn", "clone_url": "https://example.com/r"}},
		{"name": "dg", "source_type": "distgit", "source_dict": {"clone_url": "https://src.fedoraproject.org/rpms/dg"}}
	]`), &pkgs); err != nil {
		t.Fatal(err)
	}
	if _, err := enableAutoRebuild(cmd, app, ref.Ref{Owner: "o", Project: "p"}, pkgs); err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{
		{"package_name": "svn", "webhook_rebuild": true, "scm_type": "svn"},
		{"package_name": "dg", "webhook_rebuild": true},
	}
	if !reflect.DeepEqual(bodies, want) {
		t.Errorf("bodies = %v, want %v", bodies, want)
	}
}
