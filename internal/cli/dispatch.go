package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/abn/coprctl/internal/cerr"
)

// finishTree turns every usage mistake cobra finds into a structured error with
// exit code 2.
func finishTree(root *cobra.Command) {
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return cerr.Usage(err.Error()).WithHint(helpHint(cmd))
	})
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			walk(sub)
		}
		if c.HasSubCommands() {
			c.Args = cobra.ArbitraryArgs
			c.RunE = runGroup
			c.DisableFlagsInUseLine = true
			return
		}
		if check := c.Args; check != nil {
			c.Args = func(cmd *cobra.Command, args []string) error {
				if err := check(cmd, args); err != nil {
					return cerr.Usage(err.Error()).WithHint(helpHint(cmd))
				}
				return nil
			}
		}
	}
	walk(root)
}

func helpHint(cmd *cobra.Command) string {
	return fmt.Sprintf("run '%s --help'", cmd.CommandPath())
}

// runGroup handles a command that only holds subcommands. Reaching it with
// arguments means the subcommand does not exist.
func runGroup(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return cmd.Help()
	}
	err := cerr.Usage(fmt.Sprintf("unknown command %q for %q", args[0], cmd.CommandPath()))
	// 'build' is a command group here and a verb in copr-cli.
	if _, ok := migrationTable[cmd.Name()]; ok && strings.Contains(args[0], "/") {
		argv, merr := migrateArgv(append([]string{cmd.Name()}, args...))
		if merr != nil {
			return merr
		}
		return err.WithHint("run '" + commandLine(argv) + "'")
	}
	if cmd.SuggestionsMinimumDistance <= 0 {
		cmd.SuggestionsMinimumDistance = 2
	}
	if names := cmd.SuggestionsFor(args[0]); len(names) > 0 {
		for i, name := range names {
			names[i] = fmt.Sprintf("'%s %s'", cmd.CommandPath(), name)
		}
		return err.WithHint("did you mean " + strings.Join(names, " or ") + "?")
	}
	return err.WithHint(helpHint(cmd))
}
