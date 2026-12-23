package copr

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestUploadBuildSendsChroots(t *testing.T) {
	var form map[string]any
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		f, _, err := r.FormFile("json")
		if err != nil {
			t.Error(err)
			return
		}
		form = nil
		json.NewDecoder(f).Decode(&form)
		io.WriteString(w, `{"id": 1, "state": "pending"}`)
	})
	srpm := filepath.Join(t.TempDir(), "x.src.rpm")
	if err := os.WriteFile(srpm, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := New(srv.URL, nil)
	if _, err := c.UploadBuild(context.Background(), "o", "p", srpm, "", []string{"fedora-45-x86_64"}, UploadOptions{}); err != nil {
		t.Fatal(err)
	}
	if want := []any{"fedora-45-x86_64"}; !reflect.DeepEqual(form["chroots"], want) {
		t.Errorf("chroots = %v, want %v", form["chroots"], want)
	}
	if _, err := c.UploadBuild(context.Background(), "o", "p", srpm, "", nil, UploadOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := form["chroots"]; ok {
		t.Errorf("chroots sent without a selection: %v", form)
	}
}
