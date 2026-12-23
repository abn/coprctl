package manifest

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/abn/coprctl/internal/copr"
)

func TestExportDistGitCloneURL(t *testing.T) {
	const fork = "https://src.fedoraproject.org/fork/user/rpms/mock"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api_3/package/list" {
			io.WriteString(w, "{}")
			return
		}
		io.WriteString(w, `{"items": [
			{"name": "fork", "source_type": "distgit", "source_dict": {"clone_url": "`+fork+`", "forked_from": "https://src.fedoraproject.org/rpms/mock"}},
			{"name": "plain", "source_type": "distgit", "source_dict": {"clone_url": "https://src.fedoraproject.org/rpms/mock"}}
		]}`)
	}))
	defer srv.Close()
	m, err := ExportFromLive(context.Background(), copr.New(srv.URL, nil), "o", "p")
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Spec.Packages[0].Source.CloneURL; got != fork {
		t.Errorf("fork cloneUrl = %q, want %q", got, fork)
	}
	if got := m.Spec.Packages[1].Source.CloneURL; got != "" {
		t.Errorf("generated cloneUrl exported as an override: %q", got)
	}
}
