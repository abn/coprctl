package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/abn/coprctl/internal/cerr"
	"github.com/abn/coprctl/internal/detect"
	"github.com/abn/coprctl/internal/manifest"
)

// repoPath resolves the repository under inspection: the positional PATH
// wins, then --path, then the working directory.
func repoPath(flag string, args []string) string {
	if len(args) == 1 {
		return args[0]
	}
	if flag != "" {
		return flag
	}
	return "."
}

func newDetectCmd(app *App) *cobra.Command {
	var out outFlags
	var path string
	cmd := &cobra.Command{
		Use:   "detect [PATH]",
		Short: "Read-only: infer a project setup from a source repository",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p := repoPath(path, args)
			res, err := detect.Detect(p, true)
			if err != nil {
				return err
			}
			return renderResult(cmd, &out, res)
		},
	}
	out.bind(cmd)
	cmd.Flags().StringVar(&path, "path", "", "path to the source repository")
	return cmd
}

func newInitCmd(app *App) *cobra.Command {
	var out outFlags
	var path, owner, name string
	var chroots *[]string
	var yes *bool
	var dryRun, noApply bool
	cmd := &cobra.Command{
		Use:   "init [PATH]",
		Short: "Scaffold a manifest and create a working Copr project",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p := repoPath(path, args)
			res, err := detect.Detect(p, true)
			if err != nil {
				return err
			}
			if owner == "" {
				return fmt.Errorf("--owner is required non-interactively")
			}
			if len(res.Specs) == 0 {
				return fmt.Errorf("no spec files found in %s", p)
			}
			if len(*chroots) == 0 {
				return fmt.Errorf("--chroot is required (chroots cannot be guessed)")
			}
			if res.CloneURL == "" {
				return fmt.Errorf("no git origin detected; a source URL cannot be inferred")
			}
			m := res.Proposed
			if m == nil {
				m = &manifest.Manifest{}
			}
			m.Metadata.Owner = owner
			if name != "" {
				m.Metadata.Name = name
			}
			m.Spec.Chroots.Enabled = *chroots

			// Both artefacts live in the repo: the manifest next to the
			// sources it describes, and the Makefile where Copr expects it.
			manifestPath := filepath.Join(p, "copr.yaml")
			data, err := m.MarshalYAML()
			if err != nil {
				return err
			}
			makefile := "not-needed"
			var makefileTarget, makefileContent string
			repoDir := p
			if abs, err := filepath.Abs(p); err == nil {
				repoDir = abs
			}
			if res.HasCoprMake {
				makefileTarget = filepath.Join(repoDir, ".copr", "Makefile")
				makefile = "exists:" + makefileTarget
			} else if mp, ok := makefileParams(res); ok {
				makefileTarget = filepath.Join(repoDir, ".copr", "Makefile")
				makefileContent = renderCoprMakefile(mp)
				makefile = "would-write:" + makefileTarget
			}
			if dryRun {
				if isHuman(cmd, &out) {
					w := cmd.OutOrStdout()
					fmt.Fprintf(w, "dry run: would write %s (apply=%t)\n", manifestPath, !noApply)
					fmt.Fprintf(w, "project: %s/%s\n", owner, m.Metadata.Name)
					fmt.Fprintf(w, "makefile: %s\n", makefile)
					fmt.Fprintf(w, "\n--- %s ---\n%s", manifestPath, string(data))
					if makefileContent != "" {
						fmt.Fprintf(w, "\n--- %s ---\n%s", makefileTarget, makefileContent)
					}
					return nil
				}
				result := map[string]any{
					"dry_run":            true,
					"init":               false,
					"apply":              !noApply,
					"manifest":           manifestPath,
					"manifest_content":   string(data),
					"makefile":           makefile,
					"project":            owner + "/" + m.Metadata.Name,
					"packages":           len(m.Spec.Packages),
					"chroots":            len(*chroots),
					"inferred":           len(res.Specs),
					"decisions_required": res.Decisions,
				}
				if makefileContent != "" {
					result["makefile_content"] = makefileContent
				}
				return renderResult(cmd, &out, result)
			}
			if !*yes {
				if noApply {
					return fmt.Errorf("--yes is required to write files non-interactively")
				}
				return fmt.Errorf("--yes is required to write files and create the project non-interactively")
			}
			if err := os.WriteFile(manifestPath, data, 0o644); err != nil {
				return err
			}
			if makefileContent != "" {
				if err := os.MkdirAll(filepath.Dir(makefileTarget), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(makefileTarget, []byte(makefileContent), 0o644); err != nil {
					return err
				}
				makefile = "wrote:" + makefileTarget
			}
			applied := false
			if !noApply {
				// Reuse the apply logic: create the project and packages.
				if err := applyManifest(cmd.Context(), app, m, false); err != nil {
					return err
				}
				applied = true
			}
			return renderResult(cmd, &out, map[string]any{
				"init":               true,
				"applied":            applied,
				"manifest":           manifestPath,
				"makefile":           makefile,
				"project":            owner + "/" + m.Metadata.Name,
				"packages":           len(m.Spec.Packages),
				"chroots":            len(*chroots),
				"inferred":           len(res.Specs),
				"decisions_required": res.Decisions,
			})
		},
	}
	out.bind(cmd)
	cmd.Flags().StringVar(&path, "path", "", "path to the source repository")
	cmd.Flags().StringVar(&owner, "owner", "", "owner of the Copr project")
	cmd.Flags().StringVar(&name, "name", "", "Copr project name (default: repo name)")
	chroots = addChrootFlag(app, cmd, "chroots to enable", false)
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "preview generated files and planned project without writing or calling Copr")
	cmd.Flags().BoolVar(&noApply, "no-apply", false, "write local files without creating the Copr project")
	yes = addYesFlag(cmd, "assume yes", false)
	return cmd
}

func newSyncCmd(app *App) *cobra.Command {
	var out outFlags
	var file string
	var check bool
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Reconcile the manifest against the source repo and Copr",
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			m, err := loadManifest(file)
			if err != nil {
				return err
			}
			c, err := app.ReadClient()
			if err != nil {
				return err
			}
			diffs, err := m.DiffAgainst(cmd.Context(), c)
			if err != nil {
				return err
			}
			if check {
				if len(diffs) > 0 {
					return cerr.New("drift", cerr.ExitDrift, "project has drifted from the manifest")
				}
				return renderResult(cmd, &out, map[string]any{"sync": "ok"})
			}
			return renderResult(cmd, &out, map[string]any{"sync": "ok", "diffs": diffs})
		},
	}
	out.bind(cmd)
	cmd.Flags().StringVarP(&file, "file", "f", "", "manifest file")
	cmd.Flags().BoolVar(&check, "check", false, "CI gate: exit 12 on drift, mutate nothing")
	return cmd
}
