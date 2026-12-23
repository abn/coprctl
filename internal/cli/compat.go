package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// migrationTable maps copr-cli verbs to their coprctl equivalent. Values may
// contain positional placeholders {0}, {1} referencing the original args.
var migrationTable = map[string]string{
	"list":                 "project list",
	"create":               "project create",
	"modify":               "project edit",
	"delete":               "project delete --yes",
	"fork":                 "project fork",
	"regenerate-repos":     "project regenerate-repos",
	"build":                "build submit",
	"buildscm":             "build submit --source scm",
	"buildpypi":            "build submit --source pypi",
	"buildgem":             "build submit --source rubygems",
	"build-distgit":        "build submit --source distgit",
	"buildcustom":          "build submit --source custom",
	"uploadrpm":            "build submit --source upload",
	"build-package":        "build rebuild",
	"status":               "build get",
	"watch-build":          "build watch",
	"cancel":               "build cancel",
	"delete-build":         "build delete --yes",
	"download-build":       "build download",
	"list-builds":          "build list",
	"add-package-scm":      "package create --source scm",
	"edit-package-scm":     "package edit --source scm",
	"add-package-pypi":     "package create --source pypi",
	"edit-package-pypi":    "package edit --source pypi",
	"add-package-gem":      "package create --source rubygems",
	"edit-package-gem":     "package edit --source rubygems",
	"add-package-distgit":  "package create --source distgit",
	"edit-package-distgit": "package edit --source distgit",
	"add-package-custom":   "package create --source custom",
	"edit-package-custom":  "package edit --source custom",
	"list-packages":        "package list",
	"list-package-names":   "package list",
	"get-package":          "package get",
	"delete-package":       "package delete --yes",
	"reset-package":        "package reset --yes",
	"list-chroots":         "chroot list",
	"get-chroot":           "project chroot get",
	"edit-chroot":          "project chroot edit",
	"mock-config":          "project chroot get",
	"monitor":              "monitor",
	"edit-permissions":     "project permission set",
	"list-permissions":     "project permission list",
	"request-permissions":  "project permission request",
	"new-webhook-secret":   "integration rotate-secret",
	"new-api-token":        "auth rotate",
	"whoami":               "auth status",
}

// migrateArgs translates a copr-cli invocation into a coprctl invocation.
// It returns the new argv (without the leading "coprctl").
func migrateArgs(args []string) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("no copr-cli verb given")
	}
	verb := args[0]
	rest := args[1:]
	// copr-cli build and uploadrpm take the SRPM as a positional:
	// build OWNER/PROJECT file.src.rpm becomes an upload submit. coprctl
	// has no positional SRPM, so the file moves into --upload explicitly.
	// Flags after the project are preserved in order behind the new flags.
	if verb == "build" || verb == "uploadrpm" {
		translated, fallback, err := migrateUpload(rest)
		if err != nil {
			return "", err
		}
		if !fallback {
			return translated, nil
		}
	}
	target, ok := migrationTable[verb]
	if !ok {
		return "", fmt.Errorf("no migration known for copr-cli verb %q", verb)
	}
	return strings.TrimSpace(target + " " + strings.Join(rest, " ")), nil
}

// migrateUpload rewrites a positional-SRPM build onto an upload submit. It
// reports fallback when no RPM file is present, leaving the plain table
// translation to handle flag-only invocations.
func migrateUpload(rest []string) (translated string, fallback bool, err error) {
	if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
		for _, a := range rest {
			switch {
			case strings.HasSuffix(a, ".src.rpm"):
				return "", false, fmt.Errorf("put the project reference first: coprctl build submit PROJECT --source upload --upload %s", a)
			case strings.HasSuffix(a, ".rpm"):
				return "", false, fmt.Errorf("put the project reference first, then publish the prebuilt binary with --source rpm-upload --rpm")
			case strings.HasSuffix(a, ".tar.gz"):
				return "", false, fmt.Errorf("put the project reference first, then pass the RPMs in %q with --source rpm-upload --rpm", a)
			}
		}
		return "", true, nil
	}
	proj := rest[0]
	var srpm string
	var middle []string
	for _, a := range rest[1:] {
		switch {
		case strings.HasSuffix(a, ".src.rpm"):
			if srpm != "" {
				return "", false, fmt.Errorf("cannot migrate two SRPM files; submit each separately with --source upload --upload")
			}
			srpm = a
		case strings.HasSuffix(a, ".rpm"):
			return "", false, fmt.Errorf("prebuilt %q is not a source RPM; publish it with --source rpm-upload --rpm and --chroot instead", a)
		case strings.HasSuffix(a, ".tar.gz"):
			return "", false, fmt.Errorf("coprctl packs the upload tarball itself; pass the RPMs in %q with --source rpm-upload --rpm and --chroot instead", a)
		default:
			middle = append(middle, a)
		}
	}
	if srpm == "" {
		return "", true, nil
	}
	out := append([]string{proj, "--source", "upload", "--upload", srpm}, middle...)
	return "build submit " + strings.Join(out, " "), false, nil
}

func newCompatCmd(app *App) *cobra.Command {
	var run bool
	cmd := &cobra.Command{
		Use:   "compat copr-cli -- <args>",
		Short: "Translate a copr-cli invocation to coprctl",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return fmt.Errorf("usage: coprctl compat copr-cli -- <copr-cli args>")
			}
			// Accept both "compat copr-cli -- buildscm ..." and
			// "compat -- buildscm ...".
			if args[0] == "copr-cli" {
				args = args[1:]
			}
			if len(args) == 0 {
				return fmt.Errorf("usage: coprctl compat copr-cli -- <copr-cli args>")
			}
			translated, err := migrateArgs(args)
			if err != nil {
				return err
			}
			if run {
				return runTranslated(cmd, app, translated)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "coprctl "+translated)
			return nil
		},
	}
	cmd.Flags().BoolVar(&run, "run", false, "execute the translated command")
	return cmd
}

func runTranslated(cmd *cobra.Command, app *App, invocation string) error {
	return fmt.Errorf("--run execution not yet wired; translated command: coprctl %s", invocation)
}
