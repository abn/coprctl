package cli

import (
	"testing"

	"github.com/abn/coprctl/internal/manifest"
)

func TestDistGitCloneURL(t *testing.T) {
	const fork = "https://src.fedoraproject.org/fork/user/rpms/mock"

	flags := sourceFlags{sourceType: "distgit", name: "mock", cloneURL: fork}
	_, m, err := flags.sourceMap()
	if err != nil {
		t.Fatal(err)
	}
	if m["clone_url"] != fork {
		t.Errorf("flag clone_url = %v, want %s", m["clone_url"], fork)
	}

	m, _, err = packageToSource(manifest.Package{Name: "mock", Source: manifest.Source{Type: "distgit", CloneURL: fork}})
	if err != nil {
		t.Fatal(err)
	}
	if m["clone_url"] != fork {
		t.Errorf("manifest clone_url = %v, want %s", m["clone_url"], fork)
	}

	flags.cloneURL = ""
	if _, m, _ = flags.sourceMap(); m["clone_url"] != nil {
		t.Errorf("clone_url = %v, want it omitted by default", m["clone_url"])
	}
}
