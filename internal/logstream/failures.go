package logstream

import (
	"bufio"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/abn/coprctl/internal/cerr"
)

// FailureRegion is the extracted failing region of a build-chroot log.
type FailureRegion struct {
	BuildID int      `json:"build_id"`
	Chroot  string   `json:"chroot"`
	State   string   `json:"state"`
	Head    string   `json:"head,omitempty"`
	Lines   []string `json:"lines"`
	// Err is set when the log could not be read.
	Err error `json:"-" yaml:"-"`
}

// ExtractFailures fetches the log for each failed chroot of a build and
// extracts a bounded failing region using ordered heuristics. It is the
// first thing an agent should call when a build fails.
func (t *Tailer) ExtractFailures(ctx context.Context, buildID int) ([]FailureRegion, error) {
	chroots, err := t.Client.ListBuildChroots(ctx, buildID)
	if err != nil {
		return nil, err
	}
	failures := []FailureRegion{}
	sourceFailed := false
	for _, bc := range chroots {
		if !isFailed(bc.State) {
			continue
		}
		// A chroot without results never started, because the source build
		// failed. That log is the same for all of them.
		if bc.ResultURL == "" {
			if !sourceFailed {
				sourceFailed = true
				region, err := t.sourceFailure(ctx, buildID)
				if err != nil {
					return nil, err
				}
				failures = append(failures, region)
			}
			continue
		}
		url := strings.TrimRight(bc.ResultURL, "/") + "/builder-live.log.gz"
		failures = append(failures, t.failureRegion(ctx, url, buildID, bc.Chroot, bc.State))
	}
	return failures, nil
}

// sourceBuild is what a failed source build is reported as in place of a chroot.
// Copr uses the same name for its results directory.
const sourceBuild = "srpm-builds"

// sourceFailure extracts the failing region of a build's source build log.
func (t *Tailer) sourceFailure(ctx context.Context, buildID int) (FailureRegion, error) {
	b, err := t.Client.GetBuild(ctx, buildID)
	if err != nil {
		return FailureRegion{}, err
	}
	dir := b.ProjectDir
	if dir == "" {
		dir = b.ProjectName
	}
	owner := strings.TrimSuffix(strings.TrimRight(b.RepoURL, "/"), "/"+b.ProjectName)
	url := fmt.Sprintf("%s/%s/%s/%08d/builder-live.log.gz", owner, dir, sourceBuild, buildID)
	return t.failureRegion(ctx, url, buildID, sourceBuild, "failed"), nil
}

// failureRegion extracts the failing region of a log. A log that cannot be read
// is recorded in the region, so the caller knows it was not.
func (t *Tailer) failureRegion(ctx context.Context, url string, buildID int, chroot, state string) FailureRegion {
	region, err := extractRegion(ctx, t.Client.HTTP, url, buildID, chroot, state)
	if err != nil {
		return FailureRegion{BuildID: buildID, Chroot: chroot, State: state,
			Head: fmt.Sprintf("could not fetch log: %v", err), Err: err}
	}
	return region
}

// UnreadableLogs returns an error when chroots failed but not one of their logs
// could be read, so there is nothing to diagnose from.
func UnreadableLogs(buildID int, failures []FailureRegion) error {
	if len(failures) == 0 {
		return nil
	}
	gone := true
	for _, f := range failures {
		if f.Err == nil {
			return nil
		}
		gone = gone && cerr.ExitCodeFor(f.Err) == cerr.ExitNotFound
	}
	if gone {
		return cerr.New("logs_not_found", cerr.ExitNotFound,
			fmt.Sprintf("the logs of build %d are gone", buildID)).
			WithHint("Copr removes the results of old builds; rebuild the package to get a new log")
	}
	err := cerr.Transport(fmt.Sprintf("could not read any log of build %d", buildID))
	err.Retryable = true
	return err
}

func isFailed(state string) bool {
	return state == "failed"
}

const (
	linesBefore = 10
	linesAfter  = 15
	tailLines   = 40
	// causeWindow bounds the generic marker search to the end of the log.
	// Buildroot setup prints harmless errors long before the real failure.
	causeWindow = 100
)

// extractRegion downloads and decodes the log, then extracts the lines around
// the cause of the failure.
func extractRegion(ctx context.Context, hc *http.Client, url string, buildID int, chroot, state string) (FailureRegion, error) {
	lines, err := fetchLines(ctx, hc, url)
	if err != nil {
		return FailureRegion{}, err
	}
	region := FailureRegion{BuildID: buildID, Chroot: chroot, State: state}
	idx := causeIndex(lines)
	if idx < 0 {
		region.Head = "no failure marker found; showing tail"
		region.Lines = lines[max(0, len(lines)-tailLines):]
		return region, nil
	}
	end := min(idx+linesAfter, len(lines))
	for i := idx + 1; i < end; i++ {
		if isCleanupStart(lines[i]) {
			end = i
			break
		}
	}
	region.Head = fmt.Sprintf("failure near line %d of %d", idx+1, len(lines))
	region.Lines = lines[max(0, idx-linesBefore):end]
	return region, nil
}

// causeIndex returns the line that best explains the failure, or -1. Mock and
// Copr report every failure again while cleaning up, so the last error in a
// log is rarely the cause.
func causeIndex(lines []string) int {
	if i := lastIndex(lines, func(ln string) bool { return strings.HasPrefix(ln, "RPM build errors:") }); i >= 0 {
		return rpmCauseIndex(lines, i)
	}
	if i := lastIndex(lines, func(ln string) bool { return strings.Contains(ln, "!! Copr timeout") }); i >= 0 {
		return i
	}
	start := max(0, len(lines)-causeWindow)
	if i := lastIndex(lines[start:], func(ln string) bool {
		return containsAny(ln, "error:", "Error:", "Failed build dependencies:", "FAILED") &&
			!strings.HasPrefix(ln, "Copr build error:")
	}); i >= 0 {
		return start + i
	}
	return lastIndex(lines, func(ln string) bool {
		return containsAny(ln, "ERROR: Command failed", "Copr build error:")
	})
}

// rpmCauseIndex narrows an rpmbuild error summary to its cause. A failed
// scriptlet only reports its exit status there, so the first error in that
// scriptlet's own output is used instead.
func rpmCauseIndex(lines []string, summary int) int {
	exit := lastIndex(lines[:summary], func(ln string) bool {
		return strings.HasPrefix(ln, "error: Bad exit status from")
	})
	if exit < 0 {
		return summary
	}
	start := lastIndex(lines[:exit], func(ln string) bool { return strings.HasPrefix(ln, "Executing(%") })
	for i := start + 1; i < exit; i++ {
		if containsAny(lines[i], ": error: ", ": fatal error: ", "CMake Error", "FAILED", "*** [") {
			return i
		}
	}
	return exit
}

// isCleanupStart reports whether mock has moved on from the build.
func isCleanupStart(ln string) bool {
	return strings.HasPrefix(ln, "Finish: rpmbuild") || strings.HasPrefix(ln, "ERROR: Exception(")
}

func lastIndex(lines []string, match func(string) bool) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if match(lines[i]) {
			return i
		}
	}
	return -1
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// fetchLines downloads and decodes a possibly-gzip build log into lines.
func fetchLines(ctx context.Context, hc *http.Client, url string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, cerr.NotFound(url)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("log fetch failed: %d", resp.StatusCode)
	}
	var r io.Reader = resp.Body
	if strings.HasSuffix(url, ".gz") && !resp.Uncompressed {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		r = gz
	}
	var lines []string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		lines = append(lines, strings.TrimRight(sc.Text(), "\r"))
	}
	return lines, sc.Err()
}
