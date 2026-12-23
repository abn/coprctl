package cli

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/abn/coprctl/internal/cerr"
)

//go:embed skills/*.md
var skillFiles embed.FS

// skillNames lists the bundled skills. Each is a Markdown file in skills/ whose
// commands are checked against the registry by a test. {{commands}} is replaced
// with the command list, so a skill cannot describe a command that is gone.
var skillNames = []string{"coprctl", "coprctl-debug"}

// renderSkill returns the SKILL.md content of a bundled skill.
func renderSkill(name string, app *App) (string, error) {
	if !slices.Contains(skillNames, name) {
		return "", cerr.Usage(fmt.Sprintf("unknown skill %q (available: %s)", name, strings.Join(skillNames, ", ")))
	}
	data, err := skillFiles.ReadFile("skills/" + name + ".md")
	if err != nil {
		return "", err
	}
	return strings.Replace(string(data), "{{commands}}\n", skillCommands(Root(app)), 1), nil
}

// skillDescription returns the description from a skill's front matter.
func skillDescription(content string) (string, error) {
	parts := strings.SplitN(content, "---\n", 3)
	if len(parts) != 3 {
		return "", fmt.Errorf("skill has no front matter")
	}
	var meta struct {
		Description string `yaml:"description"`
	}
	err := yaml.Unmarshal([]byte(parts[1]), &meta)
	return meta.Description, err
}

// skillCommands lists the leaf commands, one line per parent, which costs far
// less context than a line per command.
func skillCommands(root *cobra.Command) string {
	var parents []string
	verbs := map[string][]string{}
	for _, l := range leafCommands(root) {
		parent, verb := "", l.path
		if i := strings.LastIndex(l.path, " "); i >= 0 {
			parent, verb = l.path[:i], l.path[i+1:]
		}
		if verbs[parent] == nil && parent != "" {
			parents = append(parents, parent)
		}
		verbs[parent] = append(verbs[parent], verb)
	}
	var md strings.Builder
	for _, p := range parents {
		fmt.Fprintf(&md, "- `coprctl %s`: %s\n", p, strings.Join(verbs[p], ", "))
	}
	fmt.Fprintf(&md, "- `coprctl`: %s\n", strings.Join(verbs[""], ", "))
	return md.String()
}

func newSkillCmd(app *App) *cobra.Command {
	var target string
	var global bool
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Print or install bundled agent skills",
	}
	cmd.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "List bundled skills",
			RunE: func(c *cobra.Command, args []string) error {
				for _, name := range skillNames {
					content, err := renderSkill(name, app)
					if err != nil {
						return err
					}
					description, err := skillDescription(content)
					if err != nil {
						return err
					}
					fmt.Fprintf(c.OutOrStdout(), "%-20s %s\n", name, description)
				}
				return nil
			},
		},
		&cobra.Command{
			Use:   "print [SKILL]",
			Short: "Print a skill to stdout (default: coprctl)",
			Args:  cobra.MaximumNArgs(1),
			RunE: func(c *cobra.Command, args []string) error {
				name := "coprctl"
				if len(args) == 1 {
					name = args[0]
				}
				content, err := renderSkill(name, app)
				if err != nil {
					return err
				}
				fmt.Fprint(c.OutOrStdout(), content)
				return nil
			},
		},
		&cobra.Command{
			Use:   "install [SKILL]",
			Short: "Install a skill into an agent skills directory",
			Args:  cobra.MaximumNArgs(1),
			RunE: func(c *cobra.Command, args []string) error {
				if global && target != "" {
					return cerr.Usage("--global and --target are mutually exclusive")
				}
				// Resolve the skills root: --target wins, then --global
				// (~/.agents/skills), then the repo-local default.
				base := target
				if base == "" {
					if global {
						home, err := os.UserHomeDir()
						if err != nil {
							return err
						}
						base = filepath.Join(home, ".agents", "skills")
					} else {
						cwd, _ := os.Getwd()
						base = filepath.Join(cwd, ".agents", "skills")
					}
				}
				// With no name, install every bundled skill so the main skill's
				// "Related skills" section never points at something missing.
				names := skillNames
				if len(args) == 1 {
					names = args
				}
				for _, name := range names {
					content, err := renderSkill(name, app)
					if err != nil {
						return err
					}
					dir := filepath.Join(base, name)
					if err := os.MkdirAll(dir, 0o755); err != nil {
						return err
					}
					if err := os.WriteFile(filepath.Join(dir, "SKILL.md"),
						[]byte(content), 0o644); err != nil {
						return err
					}
				}
				return nil
			},
		},
	)
	cmd.PersistentFlags().StringVar(&target, "target", "", "agent skills root directory (default: ./.agents/skills)")
	cmd.PersistentFlags().BoolVar(&global, "global", false, "install to ~/.agents/skills (mutually exclusive with --target)")
	return cmd
}
