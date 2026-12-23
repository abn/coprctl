package copr

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestUploadRpmBuild(t *testing.T) {
	var form map[string][]string
	files := map[string]string{}
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api_3/build/create/rpm-upload" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatal(err)
		}
		form = r.MultipartForm.Value
		f, hdr, err := r.FormFile("tarball")
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Filename != "hello.tar.gz" {
			t.Errorf("filename = %q, the server only accepts .tar.gz", hdr.Filename)
		}
		gz, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(tr)
			files[h.Name] = string(b)
		}
		json.NewEncoder(w).Encode(map[string]any{"id": 123, "state": "pending"})
	})
	dir := t.TempDir()
	a := filepath.Join(dir, "hello-1.0-1.x86_64.rpm")
	b := filepath.Join(dir, "hello-libs-1.0-1.x86_64.rpm")
	for path, data := range map[string]string{a: "abc", b: ""} {
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	epoch := 0
	build, err := New(srv.URL, TokenAuth("l", "t")).UploadRpmBuild(context.Background(), RpmUploadSubmit{
		Owner: "owner", Project: "proj", Dir: "testing",
		Name: "hello", Version: "1.0", Release: "1", Epoch: &epoch,
		RpmPaths: []string{a, b}, Chroots: []string{"fedora-44-x86_64", "fedora-45-x86_64"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if build.ID != 123 {
		t.Errorf("build id = %d", build.ID)
	}
	wantForm := map[string][]string{
		"ownername": {"owner"}, "projectname": {"proj"}, "project_dirname": {"proj:testing"},
		"name": {"hello"}, "version": {"1.0"}, "release": {"1"}, "epoch": {"0"},
		"chroots": {"fedora-44-x86_64", "fedora-45-x86_64"},
	}
	if !reflect.DeepEqual(form, wantForm) {
		t.Errorf("form = %v, want %v", form, wantForm)
	}
	// Known SHA256 vectors for "abc" and the empty string.
	var sums map[string]string
	if err := json.Unmarshal([]byte(files["upload/sha256.json"]), &sums); err != nil {
		t.Fatal(err)
	}
	wantSums := map[string]string{
		"hello-1.0-1.x86_64.rpm":      "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		"hello-libs-1.0-1.x86_64.rpm": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	}
	if !reflect.DeepEqual(sums, wantSums) {
		t.Errorf("sha256.json = %v, want %v", sums, wantSums)
	}
	delete(files, "upload/sha256.json")
	wantFiles := map[string]string{"upload/": "", "upload/hello-1.0-1.x86_64.rpm": "abc", "upload/hello-libs-1.0-1.x86_64.rpm": ""}
	if !reflect.DeepEqual(files, wantFiles) {
		t.Errorf("tarball = %v, want %v", files, wantFiles)
	}
}

func TestUploadRpmBuildChecksum(t *testing.T) {
	requests := 0
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		io.Copy(io.Discard, r.Body)
		json.NewEncoder(w).Encode(map[string]any{"id": 1, "state": "pending"})
	})
	rpm := filepath.Join(t.TempDir(), "hello.rpm")
	if err := os.WriteFile(rpm, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := New(srv.URL, nil)
	in := RpmUploadSubmit{Owner: "o", Project: "p", Name: "hello", RpmPaths: []string{rpm}, SHA256: "00"}
	if _, err := c.UploadRpmBuild(context.Background(), in); err == nil || !strings.Contains(err.Error(), "SHA256 mismatch") {
		t.Errorf("error = %v, want a SHA256 mismatch", err)
	}
	if requests != 0 {
		t.Error("a mismatching RPM was uploaded")
	}
	in.SHA256 = strings.ToUpper("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad")
	if _, err := c.UploadRpmBuild(context.Background(), in); err != nil || requests != 1 {
		t.Errorf("matching digest: err = %v, requests = %d", err, requests)
	}
}
