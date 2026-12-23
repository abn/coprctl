package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/abn/coprctl/internal/cerr"
	"github.com/abn/coprctl/internal/copr"
	"github.com/abn/coprctl/internal/events"
	"github.com/abn/coprctl/internal/ref"
)

// untilTerminal is the --until value that accepts any final state.
const untilTerminal = "terminal"

// errWatchTimeout is the cancellation cause set by --timeout.
var errWatchTimeout = errors.New("watch timed out")

func newBuildWatchCmd(app *App, out *outFlags) *cobra.Command {
	var until string
	var after int
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "watch BUILD_ID|REF...",
		Short: "Watch builds until they all finish; exits 4 if one failed or was canceled",
		Long: `Watch builds until they all finish; exits 4 if one failed or was canceled.

A project or package reference watches its unfinished builds, and exits 8 when
there are none. To wait for a build that may not exist yet, such as one a push
is about to trigger, note the newest build id first and pass it to --after.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if until != untilTerminal && !copr.IsTerminal(until) {
				return cerr.Usage(fmt.Sprintf("--until %q is not succeeded, failed, canceled, skipped, forked, or terminal", until))
			}
			var ids []int
			var refs []ref.Ref
			for _, arg := range args {
				r, err := parseRef(cmd, app, arg)
				if err != nil {
					return err
				}
				switch r.Kind {
				case ref.KindBuild:
					ids = append(ids, r.BuildID)
				case ref.KindProject, ref.KindPackage:
					refs = append(refs, r)
				default:
					return cerr.Usage(fmt.Sprintf("expected a build id, project, or package, got %q", arg))
				}
			}
			if cmd.Flags().Changed("after") && len(ids) > 0 {
				return cerr.Usage("--after needs project or package references, not build ids")
			}
			if !cmd.Flags().Changed("after") {
				after = -1
			} else if after < 0 {
				return cerr.Usage("--after needs a build id, or 0 for the first build")
			}
			c, err := app.ReadClient()
			if err != nil {
				return err
			}
			ctx, cancel := interruptible(cmd.Context())
			defer cancel()
			if timeout > 0 {
				var stop context.CancelFunc
				ctx, stop = context.WithTimeoutCause(ctx, timeout, errWatchTimeout)
				defer stop()
			}
			for _, r := range refs {
				found, err := projectBuilds(ctx, c, instanceBase(app), r, after)
				if err != nil {
					return err
				}
				ids = append(ids, found...)
			}
			return watchBuilds(ctx, cmd, c, ids, until, out)
		},
	}
	cmd.Flags().StringVar(&until, "until", untilTerminal, "stop at state (succeeded, failed, canceled, skipped, forked, terminal)")
	cmd.Flags().IntVar(&after, "after", 0, "wait for builds of the project or package newer than this build id")
	cmd.Flags().DurationVar(&timeout, "timeout", 0, "give up after this long, such as 30m, and exit 11 (default: no limit)")
	return cmd
}

// projectBuilds returns the builds to watch for a project or package. With
// after set, it polls until builds newer than that id exist and returns all of
// them, finished or not. With after negative, it returns the unfinished ones.
func projectBuilds(ctx context.Context, c *copr.Client, base string, r ref.Ref, after int) ([]int, error) {
	name, pkg := r.String(), ""
	if r.Kind == ref.KindPackage {
		pkg = r.Segment
		name += "/" + pkg
	}
	wanted := func(b copr.Build) bool {
		if after >= 0 {
			return b.ID > after
		}
		return !copr.IsTerminal(b.State)
	}
	// Builds come newest first, so a page without a wanted one ends the search.
	more := func(page []copr.Build) bool { return slices.ContainsFunc(page, wanted) }
	awaited := fmt.Sprintf("the builds of %s were listed", name)
	if after >= 0 {
		awaited = fmt.Sprintf("a build of %s newer than %d appeared", name, after)
	}
	for {
		builds, err := c.ListBuildsWhile(ctx, r.Owner, r.Project, pkg, more)
		if ctx.Err() != nil {
			return nil, watchStopped(ctx, awaited, nil)
		}
		if err != nil && (after < 0 || cerr.ExitCodeFor(err) != cerr.ExitTransport) {
			return nil, wrapGroupNotFoundHint(r.Owner, base, err)
		}
		var ids []int
		newest := copr.Build{}
		for _, b := range builds {
			if r.Dir != "" && b.ProjectDir != r.Project+":"+r.Dir {
				continue
			}
			if wanted(b) {
				ids = append(ids, b.ID)
			}
			if b.ID > newest.ID {
				newest = b
			}
		}
		if len(ids) > 0 {
			return ids, nil
		}
		if after < 0 {
			return nil, noRunningBuild(ctx, c, r, name, newest)
		}
		select {
		case <-ctx.Done():
			return nil, watchStopped(ctx, awaited, err)
		case <-time.After(pollInterval()):
		}
	}
}

// noRunningBuild reports that there is nothing to watch, naming the newest build
// so that it is not mistaken for one still to come.
func noRunningBuild(ctx context.Context, c *copr.Client, r ref.Ref, name string, newest copr.Build) error {
	message := fmt.Sprintf("%s has no builds", name)
	if newest.ID > 0 {
		message = fmt.Sprintf("no build of %s is running; the newest is %d (%s, submitted %s)",
			name, newest.ID, newest.State, time.Unix(newest.Submitted.Unix, 0).UTC().Format(time.RFC3339))
	} else if r.Kind == ref.KindPackage {
		if _, err := c.GetPackage(ctx, r.Owner, r.Project, r.Segment); err != nil {
			return err
		}
	}
	return cerr.New("no_running_build", cerr.ExitNotFound, message).
		WithHint(fmt.Sprintf("to wait for the next one, run 'coprctl build watch %s --after %d'", name, newest.ID))
}

// watchStopped explains why a watch ended before the awaited event. lastErr is
// the failure of the latest poll, if it failed.
func watchStopped(ctx context.Context, awaited string, lastErr error) error {
	if lastErr != nil {
		awaited += fmt.Sprintf("; the last poll failed: %v", lastErr)
	}
	if errors.Is(context.Cause(ctx), errWatchTimeout) {
		return cerr.New("timeout", cerr.ExitTimeout, "timed out before "+awaited)
	}
	return cerr.New("interrupted", cerr.ExitInterrupted, "stopped before "+awaited)
}

// watchBuilds polls the builds until each one reaches the until state or can no
// longer reach it, printing state changes as they happen. The error reports the
// outcome: a failed or canceled build exits 4 unless that state was asked for.
func watchBuilds(ctx context.Context, cmd *cobra.Command, c *copr.Client, ids []int, until string, out *outFlags) error {
	bus := events.New()
	defer bus.Close()
	sub := bus.Subscribe(1024)
	ctx, cancel := interruptible(ctx)
	defer cancel()
	src := &events.PollSource{Client: c, BuildIDs: ids, Interval: pollInterval()}
	go src.Run(ctx, bus)

	ended := map[int]string{}
	pending := map[int]bool{}
	for _, id := range ids {
		pending[id] = true
	}
	var lastErr error
	for len(pending) > 0 {
		select {
		case <-ctx.Done():
			return watchStopped(ctx, "every build finished", lastErr)
		case ev := <-sub:
			if ev.Kind == events.KindError {
				// Transport errors are retried on the next poll. A build that is
				// missing or off limits will never produce a state.
				switch cerr.ExitCodeFor(ev.Err) {
				case cerr.ExitNotFound, cerr.ExitAuth, cerr.ExitPermission:
					return ev.Err
				}
				lastErr = ev.Err
				continue
			}
			lastErr = nil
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
	subject := fmt.Sprintf("build %d", ev.BuildID)
	if ev.Chroot != "" {
		subject += " " + ev.Chroot
	}
	_, err := fmt.Fprintf(w, "%s: %s\n", subject, ev.State)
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
