package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/abn/coprctl/internal/cerr"
	"github.com/abn/coprctl/internal/ref"
	"github.com/abn/coprctl/internal/render"
)

func newProjectChrootGetCmd(app *App, out *outFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "get REF/CHROOT",
		Short: "Show the generated build config for a project chroot",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := parseReference(app, args[0], &ref.Options{ForceChroot: true})
			if err != nil {
				return err
			}
			r = resolveRefOwner(cmd, app, r)
			if r.Kind != ref.KindProjectChroot {
				return cerr.Usage(fmt.Sprintf("expected a project chroot reference, got %q", args[0]))
			}
			c, err := app.ReadClient()
			if err != nil {
				return err
			}
			cfg, err := c.GetProjectChrootBuildConfig(cmd.Context(), r.Owner, r.Project, r.Segment)
			if err != nil {
				return err
			}
			return renderHumanOr(cmd, out, cfg, func() *render.Table {
				t := render.NewTable("FIELD", "VALUE")
				for _, k := range render.SortedKeys(cfg) {
					t.Add(k, fmt.Sprintf("%v", cfg[k]))
				}
				return t
			})
		},
	}
	return cmd
}
