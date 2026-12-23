package copr

import (
	"context"
	"io"
	"net/http"
	"testing"
)

func TestListPackagesAcceptsListValues(t *testing.T) {
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"items": [{"name": "x", "source_type": "pypi",
			"source_dict": {"pypi_package_name": "x", "python_versions": ["3"], "spec_template": null}}]}`)
	})
	pkgs, err := New(srv.URL, nil).ListPackages(context.Background(), "o", "p")
	if err != nil {
		t.Fatal(err)
	}
	if got := pkgs[0].SourceDict.String("pypi_package_name"); got != "x" {
		t.Errorf("pypi_package_name = %q", got)
	}
	if got := pkgs[0].SourceDict.String("python_versions"); got != "" {
		t.Errorf("String of a list = %q, want empty", got)
	}
}
