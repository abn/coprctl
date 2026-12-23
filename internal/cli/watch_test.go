package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abn/coprctl/internal/cerr"
	"github.com/abn/coprctl/internal/copr"
)

// buildServer serves builds whose state advances one step per poll and then
// stays on the last state. Unknown ids are 404s.
func buildServer(t *testing.T, states map[int][]string) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	polls := map[int]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api_3/build-chroot/list" {
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
			return
		}
		id, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/api_3/build/"))
		seq, ok := states[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		n := min(polls[id], len(seq)-1)
		polls[id]++
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "state": seq[n]})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// isolateConfig keeps the developer's own profiles and caches out of a test.
func isolateConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		t.Setenv(name, dir)
	}
	t.Setenv("COPRCTL_CONFIG", "")
}

// runRoot executes the full command tree against a test server. The context
// deadline turns a command that would hang into a failure.
func runRoot(t *testing.T, url string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	isolateConfig(t)
	t.Setenv("COPRCTL_INTERVAL", "5ms")
	app := NewApp()
	app.client = copr.New(url, nil)
	root := Root(app)
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err = root.ExecuteContext(ctx)
	return out.String(), errOut.String(), err
}

func TestBuildWatchExitCode(t *testing.T) {
	srv := buildServer(t, map[int][]string{
		1: {"succeeded"},
		2: {"running", "running", "running", "failed"},
		3: {"running", "canceled"},
		4: {"skipped"},
		5: {"forked"},
	})
	tests := []struct {
		name string
		args []string
		want int
		msg  string
	}{
		{"succeeded", []string{"1"}, cerr.ExitOK, ""},
		{"skipped", []string{"4"}, cerr.ExitOK, ""},
		{"forked", []string{"5"}, cerr.ExitOK, ""},
		{"failed", []string{"2"}, cerr.ExitBuildFailed, "build 2 failed"},
		{"canceled", []string{"3"}, cerr.ExitBuildFailed, "build 3 canceled"},
		{"waits for every build", []string{"1", "2", "3"}, cerr.ExitBuildFailed, "build 2 failed, build 3 canceled"},
		{"until the state it reached", []string{"2", "--until", "failed"}, cerr.ExitOK, ""},
		{"until a state it can no longer reach", []string{"2", "--until", "succeeded"}, cerr.ExitBuildFailed, "build 2 failed"},
		{"until failed but it succeeded", []string{"1", "--until", "failed"}, cerr.ExitGeneric, "build 1 succeeded"},
		{"unknown until", []string{"1", "--until", "done"}, cerr.ExitUsage, "--until"},
		{"missing build", []string{"99"}, cerr.ExitNotFound, "not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, _, err := runRoot(t, srv.URL, append([]string{"build", "watch"}, tt.args...)...)
			if got := cerr.ExitCodeFor(err); got != tt.want {
				t.Fatalf("exit code = %d (%v), want %d; output:\n%s", got, err, tt.want, out)
			}
			if tt.msg != "" && !strings.Contains(err.Error(), tt.msg) {
				t.Errorf("error = %q, want it to contain %q", err, tt.msg)
			}
		})
	}
}

func TestBuildWatchCanceledContext(t *testing.T) {
	srv := buildServer(t, map[int][]string{1: {"running"}})
	_, _, err := runRoot(t, srv.URL, "build", "watch", "1")
	if got := cerr.ExitCodeFor(err); got != cerr.ExitInterrupted {
		t.Fatalf("exit code = %d (%v), want %d", got, err, cerr.ExitInterrupted)
	}
}

// Chroots finish together with the build, so their states must be printed
// before the watch ends.
func TestBuildWatchPrintsEveryChroot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api_3/build-chroot/list" {
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{
				map[string]any{"name": "b", "state": "failed"}, map[string]any{"name": "a", "state": "succeeded"},
			}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "state": "failed"})
	}))
	t.Cleanup(srv.Close)
	out, _, err := runRoot(t, srv.URL, "build", "watch", "1")
	if want := "build 1 a: succeeded\nbuild 1 b: failed\nbuild 1: failed\n"; out != want {
		t.Errorf("err = %v, output:\n%swant:\n%s", err, out, want)
	}
}
