package sitewiki

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLLMsTxt(t *testing.T) {
	root := writeFixture(t)
	adr := filepath.Join(root, "adr")
	if err := os.MkdirAll(adr, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(adr, "0001-x.md"), []byte("---\ntitle: ADR 0001\n---\n\n# ADR 0001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := r.RenderAll(root, out); err != nil {
		t.Fatal(err)
	}
	got := read(t, filepath.Join(out, "llms.txt"))
	if !strings.HasPrefix(got, "# coprctl\n\n> ") {
		t.Errorf("llms.txt should open with the name and a summary, got %q", got[:min(len(got), 60)])
	}
	for _, want := range []string{
		"coprctl skill install",
		"## Usage\n",
		"- [Quick start](https://coprctl.lab.abn.is/wiki/usage/quickstart.html): First steps.\n",
		"- [Instances](https://coprctl.lab.abn.is/wiki/usage/instances.html)\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("llms.txt missing %q", want)
		}
	}
	// Agents may skip the Optional section, so project internals go there.
	opt := strings.Index(got, "## Optional\n")
	if opt < 0 || strings.Index(got, "ADR 0001") < opt || strings.Index(got, "Quick start") > opt {
		t.Errorf("decision records should be listed under Optional:\n%s", got)
	}
}
