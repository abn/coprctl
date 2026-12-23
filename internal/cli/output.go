package cli

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/abn/coprctl/internal/cerr"
	"github.com/abn/coprctl/internal/config"
	"github.com/abn/coprctl/internal/ref"
	"github.com/abn/coprctl/internal/render"
)

// common output flag state.
type outFlags struct {
	format string
	fields string
}

func (o *outFlags) bind(cmd *cobra.Command) {
	cmd.PersistentFlags().StringVarP(&o.format, "output", "o", "auto", "output format: table, plain, json, jsonl, yaml")
	cmd.PersistentFlags().StringVar(&o.fields, "fields", "", "comma-separated top-level fields to show")
}

// fieldList returns the fields named by --fields, or nil when it is unset.
func (o *outFlags) fieldList() []string {
	var fields []string
	for _, f := range strings.Split(o.fields, ",") {
		if f = strings.TrimSpace(f); f != "" {
			fields = append(fields, f)
		}
	}
	return fields
}

// resolveFormat returns the effective output format, resolving the default
// ("auto" or empty) to table on a TTY and json off one so piped output stays
// machine-readable.
func resolveFormat(cmd *cobra.Command, format string) string {
	if format == "" || format == "auto" {
		if isTTY(cmd) {
			return "table"
		}
		return "json"
	}
	return format
}

// isHuman reports whether to print a command's hand-built human output: the
// effective format is table or plain and --fields is unset. Selected fields are
// named after the machine shape, so they are always rendered from it. The auto
// default is human only on a TTY.
func isHuman(cmd *cobra.Command, o *outFlags) bool {
	if len(o.fieldList()) > 0 {
		return false
	}
	f, err := render.ParseFormat(resolveFormat(cmd, o.format))
	if err != nil {
		return false
	}
	return f == render.FormatTable || f == render.FormatPlain
}

// renderResult writes v using the requested format.
func renderResult(cmd *cobra.Command, o *outFlags, v any) error {
	f, err := render.ParseFormat(resolveFormat(cmd, o.format))
	if err != nil {
		return cerr.Usage(err.Error())
	}
	if fields := o.fieldList(); len(fields) > 0 {
		projected, unknown, known, err := render.Project(v, fields)
		if err != nil {
			return err
		}
		// Only warn: the command may already have submitted a build, and a
		// failure here would read as if it had not.
		for _, name := range unknown {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: unknown field %q (available: %s)\n", name, strings.Join(known, ", "))
		}
		v = projected
	}
	// Color the human formats only on an interactive terminal, and never when
	// NO_COLOR is set or TERM is dumb.
	useColor := f == render.FormatTable || f == render.FormatPlain
	if useColor && (os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb") {
		useColor = false
	}
	if useColor && !isTTY(cmd) {
		useColor = false
	}
	return render.RenderColored(cmd.OutOrStdout(), f, v, useColor)
}

// renderHumanOr renders a human table when the output format is human, else
// renders v machine-readably. build returns the table; it is only called for
// human output.
func renderHumanOr(cmd *cobra.Command, o *outFlags, v any, build func() *render.Table) error {
	if isHuman(cmd, o) {
		return renderResult(cmd, o, build())
	}
	return renderResult(cmd, o, v)
}

// renderTableRows renders rows as a human table, or v machine-readably.
func renderTableRows(cmd *cobra.Command, o *outFlags, headers []string, rows [][]string, v any) error {
	return renderHumanOr(cmd, o, v, func() *render.Table {
		t := render.NewTable(headers...)
		for _, row := range rows {
			t.Add(row...)
		}
		return t
	})
}

// isTTY reports whether stdout is an interactive terminal. Output defaults to
// json when not a TTY, which is the agent-friendly default.
func isTTY(cmd *cobra.Command) bool {
	f := cmd.OutOrStdout()
	if f != os.Stdout {
		return false
	}
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	return term.IsTerminal(int(os.Stdout.Fd()))
}

func requireOne(args []string, usage string) (string, error) {
	if len(args) < 1 {
		return "", cerr.Usage(fmt.Sprintf("expected %s", usage))
	}
	return args[0], nil
}

// resolveRefOwner fills in an empty owner on a project-family ref from the
// effective username (configured, or resolved live from the credentials), so a
// bare project name means "the current user". Build refs have no owner and are
// left untouched.
func resolveRefOwner(cmd *cobra.Command, app *App, r ref.Ref) ref.Ref {
	if r.Owner != "" {
		return r
	}
	switch r.Kind {
	case ref.KindProject, ref.KindPackage, ref.KindProjectChroot:
	default:
		return r
	}
	if username := app.Username(cmd.Context()); username != "" {
		r.Owner = username
	}
	return r
}

// parseReference parses a reference or the URL of a Copr web page; one that is
// malformed is a usage error.
func parseReference(app *App, s string, opts *ref.Options) (ref.Ref, error) {
	s, err := resolveURL(app, s)
	if err != nil {
		return ref.Ref{}, err
	}
	r, err := ref.Parse(s, opts)
	if err != nil {
		return r, cerr.Usage(err.Error()).
			WithHint("a reference is owner/project, owner/project/package, or a build id")
	}
	return r, nil
}

// resolveURL replaces the URL of a Copr web page with the reference it shows and
// returns anything else unchanged. A page of another instance is an error, since
// its reference would resolve to something else on this one.
func resolveURL(app *App, s string) (string, error) {
	host, r, ok := ref.FromURL(s)
	if !ok {
		return s, nil
	}
	base := instanceBase(app)
	if u, err := url.Parse(base); err != nil || !strings.EqualFold(u.Host, host) {
		return "", cerr.Usage(fmt.Sprintf("%s is on %s, but the active profile uses %s", s, host, base)).
			WithHint("select the matching profile with --profile")
	}
	if r == "" {
		return "", cerr.Usage(fmt.Sprintf("%s does not name a build, project, or package", s))
	}
	return r, nil
}

// parseRef parses a project-family reference. A bare project name defaults to
// the effective username; build refs are passed through untouched.
func parseRef(cmd *cobra.Command, app *App, s string) (ref.Ref, error) {
	r, err := parseReference(app, s, nil)
	if err != nil {
		return r, err
	}
	return resolveRefOwner(cmd, app, r), nil
}

// parseBuildRef parses a reference and requires it to be a build.
func parseBuildRef(app *App, args []string) (ref.Ref, error) {
	r, err := parseReference(app, args[0], nil)
	if err != nil {
		return r, err
	}
	if r.Kind != ref.KindBuild {
		return r, cerr.Usage(fmt.Sprintf("expected a build id, got %q", args[0]))
	}
	return r, nil
}

// parseBuildChrootRef parses a reference and requires it to be a build chroot.
func parseBuildChrootRef(app *App, args []string) (ref.Ref, error) {
	r, err := parseReference(app, args[0], nil)
	if err != nil {
		return r, err
	}
	if r.Kind != ref.KindBuildChroot {
		return r, cerr.Usage(fmt.Sprintf("expected a build/chroot reference, got %q", args[0]))
	}
	return r, nil
}

// parseBuildID parses a build reference and returns its integer id.
func parseBuildID(app *App, args []string) (int, error) {
	r, err := parseBuildRef(app, args)
	if err != nil {
		return 0, err
	}
	return r.BuildID, nil
}

// parseBuildIDs parses build references and returns their integer ids.
func parseBuildIDs(app *App, args []string) ([]int, error) {
	ids := make([]int, 0, len(args))
	for _, a := range args {
		id, err := parseBuildID(app, []string{a})
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// parsePackageRef parses a reference requiring ForcePackage and defaults a bare
// owner to the effective username.
func parsePackageRef(cmd *cobra.Command, app *App, args []string) (ref.Ref, error) {
	r, err := parseReference(app, args[0], &ref.Options{ForcePackage: true})
	if err != nil {
		return r, err
	}
	return resolveRefOwner(cmd, app, r), nil
}

// confirmRequired returns a usage error naming the confirmation flag that a
// non-interactive destructive command needs.
func confirmRequired(flag string) error {
	return cerr.Usage(fmt.Sprintf("this is a destructive operation; pass %s to confirm", flag))
}

// instanceBase returns the effective instance base URL, falling back to the
// production instance.
func instanceBase(app *App) string {
	if prof, _, err := app.profileForUse(); err == nil && prof.BaseURL() != "" {
		return prof.BaseURL()
	}
	return config.DefaultProductionURL
}

// groupActivationHint returns the remediation hint for an unactivated group
// owner, or "" when owner is not a group.
func groupActivationHint(baseURL, owner string) string {
	if !strings.HasPrefix(owner, "@") {
		return ""
	}
	return fmt.Sprintf("group %q is not activated; activate it at %s/groups/list/my first",
		owner, strings.TrimRight(baseURL, "/"))
}

// wrapGroupNotFoundHint wraps an error from a @group-owner operation with an
// activation hint when the error is a not-found.
func wrapGroupNotFoundHint(owner, baseURL string, err error) error {
	if !strings.HasPrefix(owner, "@") {
		return err
	}
	if cerr.ExitCodeFor(err) != cerr.ExitNotFound {
		return err
	}
	return cerr.New("not_found", cerr.ExitNotFound, groupActivationHint(baseURL, owner)).Wrap(err)
}
