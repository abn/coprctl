package cli

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/abn/coprctl/internal/cerr"
	"github.com/abn/coprctl/internal/ref"
)

// migrationTable maps copr-cli verbs to their coprctl equivalent.
var migrationTable = map[string]string{
	"list":                  "project list",
	"create":                "project create",
	"modify":                "project edit",
	"delete":                "project delete --yes",
	"fork":                  "project fork",
	"regenerate-repos":      "project regenerate-repos",
	"build":                 "build submit",
	"buildscm":              "build submit --source scm",
	"buildpypi":             "build submit --source pypi",
	"buildgem":              "build submit --source rubygems",
	"build-distgit":         "build submit --source distgit",
	"buildcustom":           "build submit --source custom",
	"uploadrpm":             "build submit --source upload",
	"build-package":         "build rebuild",
	"status":                "build get",
	"watch-build":           "build watch",
	"cancel":                "build cancel",
	"delete-build":          "build delete --yes",
	"download-build":        "build download",
	"list-builds":           "build list",
	"get":                   "project get",
	"add-package-scm":       "package create --source scm",
	"edit-package-scm":      "package edit --source scm",
	"add-package-pypi":      "package create --source pypi",
	"edit-package-pypi":     "package edit --source pypi",
	"add-package-gem":       "package create --source rubygems",
	"edit-package-gem":      "package edit --source rubygems",
	"add-package-rubygems":  "package create --source rubygems",
	"edit-package-rubygems": "package edit --source rubygems",
	"add-package-distgit":   "package create --source distgit",
	"edit-package-distgit":  "package edit --source distgit",
	"add-package-custom":    "package create --source custom",
	"edit-package-custom":   "package edit --source custom",
	"list-packages":         "package list",
	"list-package-names":    "package list",
	"get-package":           "package get",
	"delete-package":        "package delete --yes",
	"reset-package":         "package reset --yes",
	"list-chroots":          "chroot list",
	"get-chroot":            "project chroot get",
	"mock-config":           "project chroot get",
	"monitor":               "monitor",
	"edit-permissions":      "project permission set",
	"list-permissions":      "project permission list",
	"request-permissions":   "project permission request",
	"new-webhook-secret":    "integration rotate-secret",
	"new-api-token":         "auth rotate",
	"whoami":                "auth status",
}

// migrateArgv translates a copr-cli invocation into coprctl arguments. It fails
// rather than return a command line that coprctl would not accept.
func migrateArgv(args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, cerr.Usage("no copr-cli verb given")
	}
	verb := args[0]
	target, ok := migrationTable[verb]
	if !ok {
		return nil, cerr.Usage(fmt.Sprintf("no migration known for copr-cli verb %q", verb))
	}
	path := targetPath(target)
	cmd, _, err := Root(NewApp()).Find(strings.Fields(path))
	if err != nil {
		return nil, err
	}
	positionals, flags, err := migrateFlags(cmd, path, args[1:])
	if err != nil {
		return nil, err
	}
	targetFlags := strings.Fields(strings.TrimPrefix(target, path))
	if (verb == "build" || verb == "uploadrpm") && len(positionals) > 1 {
		targetFlags, err = migrateSources(positionals[1:])
		if err != nil {
			return nil, err
		}
		positionals = positionals[:1]
	}
	if path == "project chroot get" && len(positionals) == 2 {
		positionals = []string{positionals[0] + "/" + positionals[1]}
	}
	rest := slices.Concat(positionals, targetFlags, flags)
	err = cmd.ParseFlags(rest)
	if err == nil {
		err = cmd.ValidateArgs(cmd.Flags().Args())
	}
	if err != nil {
		return nil, cerr.Usage(fmt.Sprintf("copr-cli %s is 'coprctl %s', which takes other arguments: %v", verb, path, err)).
			WithHint(helpHint(cmd))
	}
	return append(strings.Fields(path), rest...), nil
}

// targetPath returns the command path of a migration target, without flags.
func targetPath(target string) string {
	path, _, _ := strings.Cut(target, " --")
	return path
}

// migrateFlags separates copr-cli positionals from flags and adapts the flags
// whose shape differs in coprctl: a package name is part of the reference, a
// switch takes no on or off, and builds are never waited for unless asked. cmd
// is the coprctl command, which tells the flags that take a value.
func migrateFlags(cmd *cobra.Command, path string, args []string) (positionals, flags []string, err error) {
	refTakesName := strings.HasPrefix(path, "package ") || path == "build rebuild"
	name := ""
	for i := 0; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "-") || args[i] == "-" {
			positionals = append(positionals, args[i])
			continue
		}
		flag, value, hasValue := strings.Cut(args[i], "=")
		if flag == "-r" {
			flag = "--chroot"
		}
		if flag == "--nowait" {
			continue
		}
		known := cmd.Flag(strings.TrimLeft(flag, "-"))
		isName := flag == "--name" && refTakesName
		isSwitch := known != nil && known.NoOptDefVal != ""
		next := ""
		if i+1 < len(args) {
			next = args[i+1]
		}
		switch {
		case hasValue:
		case isName || flag == "--output-format" || (known != nil && !isSwitch):
			if i+1 == len(args) {
				return nil, nil, cerr.Usage(flag + " needs a value")
			}
			value, hasValue = next, true
			i++
		case isSwitch && (next == "on" || next == "off"):
			value, hasValue = next, true
			i++
		}
		switch {
		case isName:
			name = value
		case flag == "--output-format":
			if value != "json" {
				value = "plain"
			}
			flags = append(flags, "--output", value)
		case isSwitch && value == "on":
			flags = append(flags, flag)
		case isSwitch && value == "off":
			flags = append(flags, flag+"=false")
		case hasValue && strings.HasPrefix(value, "-"):
			flags = append(flags, flag+"="+value)
		case hasValue:
			flags = append(flags, flag, value)
		default:
			flags = append(flags, flag)
		}
	}
	if name != "" {
		if len(positionals) == 0 {
			return nil, nil, cerr.Usage(fmt.Sprintf("no project given for package %q", name))
		}
		if _, _, ok := ref.FromURL(positionals[0]); ok {
			positionals[0] = strings.TrimRight(positionals[0], "/") + "/package"
		}
		positionals[0] += "/" + name
	}
	return positionals, flags, nil
}

// migrateSources returns the source flags for the files or URLs that copr-cli
// takes as positionals.
func migrateSources(sources []string) ([]string, error) {
	var urls, files []string
	for _, src := range sources {
		switch {
		case strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "http://"):
			urls = append(urls, "--url", src)
		case strings.HasSuffix(src, ".src.rpm"):
			files = append(files, src)
		case strings.HasSuffix(src, ".rpm"), strings.HasSuffix(src, ".tar.gz"):
			return nil, cerr.Usage(fmt.Sprintf("%q holds built RPMs, not a source RPM", src)).
				WithHint("publish them with 'coprctl build submit PROJECT --source rpm-upload --rpm FILE --chroot CHROOT'")
		default:
			return nil, cerr.Usage(fmt.Sprintf("%q is not a source RPM", src)).
				WithHint("build a local spec with 'coprctl build submit PROJECT --from DIR'")
		}
	}
	switch {
	case len(files) == 0:
		return append([]string{"--source", "url"}, urls...), nil
	case len(files) == 1 && len(urls) == 0:
		return []string{"--source", "upload", "--upload", files[0]}, nil
	}
	return nil, cerr.Usage("coprctl submits one source RPM at a time").
		WithHint("run 'coprctl build submit PROJECT --source upload --upload FILE' for each")
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// commandLine renders coprctl arguments as a command to paste into a shell.
func commandLine(argv []string) string {
	words := []string{"coprctl"}
	for _, a := range argv {
		if !shellSafe.MatchString(a) {
			a = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		words = append(words, a)
	}
	return strings.Join(words, " ")
}

func newCompatCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compat copr-cli <args>",
		Short: "Translate a copr-cli invocation to coprctl",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Accept the verb with or without a leading "copr-cli" and "--".
			for len(args) > 0 && (args[0] == "copr-cli" || args[0] == "--") {
				args = args[1:]
			}
			argv, err := migrateArgv(args)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), commandLine(argv))
			return nil
		},
	}
	// Flags after the first word belong to copr-cli.
	cmd.Flags().SetInterspersed(false)
	return cmd
}

// addCoprCliVerbs accepts copr-cli verbs as hidden commands. A verb that only
// reads runs its equivalent. Any other verb names the equivalent and stops: the
// two tools differ in what they confirm and wait for, so running it is a
// decision for the caller.
func addCoprCliVerbs(app *App, root *cobra.Command) {
	taken := map[string]bool{}
	for _, c := range root.Commands() {
		taken[c.Name()] = true
	}
	for verb, target := range migrationTable {
		if taken[verb] {
			continue
		}
		path := targetPath(target)
		root.AddCommand(&cobra.Command{
			Use:                verb,
			Short:              "copr-cli verb for 'coprctl " + path + "'",
			Hidden:             true,
			DisableFlagParsing: true,
			RunE: func(cmd *cobra.Command, args []string) error {
				if slices.Contains(args, "--help") || slices.Contains(args, "-h") {
					return runArgv(cmd, app, append(strings.Fields(path), "--help"))
				}
				argv, err := migrateArgv(append([]string{verb}, args...))
				if err != nil {
					return err
				}
				if commandTier(path) == tierRead {
					return runArgv(cmd, app, argv)
				}
				argv = slices.DeleteFunc(argv, func(a string) bool { return a == "--yes" })
				return cerr.Usage(fmt.Sprintf("%q is a copr-cli command; nothing was changed", verb)).
					WithHint("run '" + commandLine(argv) + "'")
			},
		})
	}
}

// runArgv runs another coprctl command line in place of cmd.
func runArgv(cmd *cobra.Command, app *App, argv []string) error {
	root := Root(app)
	root.SetIn(cmd.InOrStdin())
	root.SetOut(cmd.OutOrStdout())
	root.SetErr(cmd.ErrOrStderr())
	root.SetArgs(argv)
	return root.ExecuteContext(cmd.Context())
}
