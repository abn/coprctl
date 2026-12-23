package sitewiki

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const llmsIntro = `# coprctl

> A command line for the Fedora Copr build service. It sets up projects, builds
> packages locally and in Copr, explains failed builds and reconciles a project
> against a copr.yaml manifest.

Install on Fedora with ` + "`sudo dnf copr enable abn/coprctl && sudo dnf install coprctl`" + `,
or anywhere with ` + "`go install github.com/abn/coprctl/cmd/coprctl@latest`" + `.

` + "`coprctl skill install coprctl --target SKILLS_DIR`" + ` and
` + "`coprctl skill install coprctl-debug --target SKILLS_DIR`" + ` install agent skills that
match the installed version. ` + "`coprctl schema`" + ` prints every command as JSON.
`

// optionalSections hold project internals that a coprctl user can skip.
var optionalSections = map[string]bool{"design": true, "adr": true, "contribution": true}

// writeLLMs emits llms.txt, the index of the docs for language models.
func (r *Renderer) writeLLMs(out string) error {
	var main, optional strings.Builder
	for _, s := range r.sections {
		b := &main
		if optionalSections[s.ID] {
			b = &optional
		} else {
			fmt.Fprintf(b, "\n## %s\n\n", s.Title)
		}
		for _, p := range s.Pages {
			if p.Slug == "index" || strings.HasSuffix(p.Slug, "/index") {
				continue
			}
			fmt.Fprintf(b, "- [%s](%s/wiki/%s)", p.Title, sitemapBase, pageURL(p))
			if p.Description != "" {
				fmt.Fprintf(b, ": %s", p.Description)
			}
			b.WriteString("\n")
		}
	}
	text := llmsIntro + main.String()
	if optional.Len() > 0 {
		text += "\n## Optional\n\n" + optional.String()
	}
	return os.WriteFile(filepath.Join(out, "llms.txt"), []byte(text), 0o644)
}
