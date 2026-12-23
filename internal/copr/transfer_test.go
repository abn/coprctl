package copr

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTransfersOutliveTheAPITimeout(t *testing.T) {
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		time.Sleep(150 * time.Millisecond)
		io.WriteString(w, `{"id": 1, "state": "pending"}`)
	})
	dir := t.TempDir()
	file := filepath.Join(dir, "x.rpm")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := New(srv.URL, nil).WithHTTP(&http.Client{Timeout: 50 * time.Millisecond})
	ctx := context.Background()

	if _, err := c.UploadBuild(ctx, "o", "p", file, "", nil, UploadOptions{}); err != nil {
		t.Errorf("SRPM upload: %v", err)
	}
	if _, err := c.UploadRpmBuild(ctx, RpmUploadSubmit{Owner: "o", Project: "p", Name: "x", RpmPaths: []string{file}}); err != nil {
		t.Errorf("RPM upload: %v", err)
	}
	if err := c.DownloadFile(ctx, srv.URL+"/x.rpm", filepath.Join(dir, "out.rpm")); err != nil {
		t.Errorf("download: %v", err)
	}
	if err := c.Get(ctx, "/x", nil, nil); err == nil {
		t.Error("an ordinary API call must keep the short timeout")
	}
}
