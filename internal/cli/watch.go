package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/abn/coprctl/internal/cerr"
	"github.com/abn/coprctl/internal/copr"
	"github.com/abn/coprctl/internal/events"
)

// untilTerminal is the --until value that accepts any final state.
const untilTerminal = "terminal"

func newBuildWatchCmd(app *App, out *outFlags) *cobra.Command {
	var until string
	cmd := &cobra.Command{
		Use:   "watch BUILD_ID...",
		Short: "Watch builds until they all finish; exits 4 if one failed or was canceled",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if until != untilTerminal && !copr.IsTerminal(until) {
				return cerr.Usage(fmt.Sprintf("--until %q is not succeeded, failed, canceled, skipped, or terminal", until))
			}
			ids, err := parseBuildIDs(app, args)
			if err != nil {
				return err
			}
			c, err := app.ReadClient()
			if err != nil {
				return err
			}
			return watchBuilds(cmd, c, ids, until, out)
		},
	}
	cmd.Flags().StringVar(&until, "until", untilTerminal, "stop at state (succeeded, failed, canceled, skipped, terminal)")
	return cmd
}

// watchBuilds polls the builds until each one reaches the until state or can no
// longer reach it, printing state changes as they happen. The error reports the
// outcome: a failed or canceled build exits 4 unless that state was asked for.
func watchBuilds(cmd *cobra.Command, c *copr.Client, ids []int, until string, out *outFlags) error {
	bus := events.New()
	defer bus.Close()
	sub := bus.Subscribe(1024)
	ctx, cancel := interruptible(cmd.Context())
	defer cancel()
	src := &events.PollSource{Client: c, BuildIDs: ids, Interval: pollInterval()}
	go src.Run(ctx, bus)

	ended := map[int]string{}
	pending := map[int]bool{}
	for _, id := range ids {
		pending[id] = true
	}
	for len(pending) > 0 {
		select {
		case <-ctx.Done():
			return cerr.New("interrupted", cerr.ExitInterrupted, "stopped watching before every build finished")
		case ev := <-sub:
			if ev.Kind == events.KindError {
				// Transport errors are retried on the next poll. A build that is
				// missing or off limits will never produce a state.
				switch cerr.ExitCodeFor(ev.Err) {
				case cerr.ExitNotFound, cerr.ExitAuth, cerr.ExitPermission:
					return ev.Err
				}
				continue
			}
			if err := printWatchEvent(cmd.OutOrStdout(), ev, out); err != nil {
				return err
			}
			if ev.Kind == events.KindBuildState && (ev.State == until || copr.IsTerminal(ev.State)) {
				ended[ev.BuildID] = ev.State
				delete(pending, ev.BuildID)
			}
		}
	}
	return watchOutcome(ended, until)
}

func printWatchEvent(w io.Writer, ev events.Event, out *outFlags) error {
	if out.format == "jsonl" || len(out.fieldList()) > 0 {
		return printEvent(w, ev, out.fieldList())
	}
	if ev.Chroot != "" {
		_, err := fmt.Fprintf(w, "build %d %s: %s -> %s\n", ev.BuildID, ev.Chroot, ev.Prev, ev.State)
		return err
	}
	_, err := fmt.Fprintf(w, "build %d: %s\n", ev.BuildID, ev.State)
	return err
}

// watchOutcome turns the final state of each build into the command's result.
func watchOutcome(ended map[int]string, until string) error {
	ids := make([]int, 0, len(ended))
	for id := range ended {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	var missed []string
	hint := ""
	unsuccessful := false
	for _, id := range ids {
		state := ended[id]
		bad := state == "failed" || state == "canceled"
		if state == until || (until == untilTerminal && !bad) {
			continue
		}
		missed = append(missed, fmt.Sprintf("build %d %s", id, state))
		unsuccessful = unsuccessful || bad
		if state == "failed" && hint == "" {
			hint = fmt.Sprintf("run 'coprctl log failures %d'", id)
		}
	}
	if len(missed) == 0 {
		return nil
	}
	message := strings.Join(missed, ", ")
	if unsuccessful {
		return cerr.New("build_failed", cerr.ExitBuildFailed, message).WithHint(hint)
	}
	return cerr.New("state_not_reached", cerr.ExitGeneric, fmt.Sprintf("%s, not %s", message, until))
}
