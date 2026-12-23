package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/abn/coprctl/internal/cerr"
)

// projectServer lists the given pages of builds, one per request to
// /build/list, and stays on the last. Each build is id:state[:dir], newest first.
// A listed build has finished by the time it is fetched on its own.
func projectServer(t *testing.T, final map[int]string, pages ...string) *httptest.Server {
	t.Helper()
	var n atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api_3/build/list":
			if r.URL.Query().Get("offset") != "0" && r.URL.Query().Get("offset") != "" {
				_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
				return
			}
			items := []any{}
			for _, b := range strings.Fields(pages[min(int(n.Add(1))-1, len(pages)-1)]) {
				id, state, _ := strings.Cut(b, ":")
				state, dir, _ := strings.Cut(state, ":")
				if dir != "" {
					dir = "p:" + dir
				}
				num, _ := strconv.Atoi(id)
				items = append(items, map[string]any{"id": num, "state": state, "project_dirname": dir, "source_package": map[string]any{"name": "pkg", "version": "1-1"}})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
		case r.URL.Path == "/api_3/build-chroot/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{"name": "fedora-45-x86_64", "state": "succeeded"}}})
		default:
			id, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/api_3/build/"))
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "state": final[id]})
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestBuildWatchProject(t *testing.T) {
	final := map[int]string{11: "succeeded", 12: "succeeded", 13: "failed"}
	tests := []struct {
		name  string
		pages []string
		args  string
		exit  int
		out   []string
		not   string
		err   string
	}{
		{"running builds", []string{"13:running 12:pending 11:succeeded"}, "o/p", cerr.ExitBuildFailed,
			[]string{"build 12: succeeded", "build 13: failed"}, "build 11", "build 13 failed"},
		{"nothing running", []string{"11:succeeded 10:failed"}, "o/p", cerr.ExitNotFound,
			nil, "build 11:", "--after 11"},
		{"forked builds are finished", []string{"11:forked"}, "o/p", cerr.ExitNotFound, nil, "", "--after 11"},
		{"no builds yet", []string{""}, "o/p", cerr.ExitNotFound, nil, "", "--after 0"},
		{"after waits for a new build", []string{"11:succeeded", "11:succeeded", "12:pending 11:succeeded"}, "o/p --after 11", 0,
			[]string{"build 12: succeeded", "build 12 fedora-45-x86_64: succeeded"}, "build 11", ""},
		{"after takes a build that already finished", []string{"12:succeeded 11:succeeded"}, "o/p/pkg --after 11", 0,
			[]string{"build 12: succeeded"}, "build 11", ""},
		{"timeout before a build appears", []string{"11:succeeded"}, "o/p --after 11 --timeout 50ms", cerr.ExitTimeout, nil, "", "newer than 11"},
		{"nothing running in a group project", []string{"11:succeeded"}, "@g/p", cerr.ExitNotFound, nil, "", "--after 11"},
		{"missing package", []string{""}, "o/p/nope", cerr.ExitNotFound, nil, "", "not found"},
		{"side directory", []string{"13:running 12:pending:pr:1"}, "o/p:pr:1", 0, []string{"build 12: succeeded"}, "build 13", ""},
		{"nothing running in a side directory", []string{"13:running 11:succeeded:pr:1"}, "o/p:pr:1", cerr.ExitNotFound, nil, "", "o/p:pr:1 --after 11"},
		{"negative after", []string{""}, "o/p --after -5", cerr.ExitUsage, nil, "", "--after"},
		{"after needs a project", []string{""}, "12 --after 11", cerr.ExitUsage, nil, "", "--after"},
		{"a chroot is not watchable", []string{""}, "12/fedora-45-x86_64", cerr.ExitUsage, nil, "", "build id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := projectServer(t, final, tt.pages...)
			out, _, err := runRoot(t, srv.URL, append([]string{"build", "watch"}, strings.Fields(tt.args)...)...)
			if got := cerr.ExitCodeFor(err); got != tt.exit {
				t.Fatalf("exit = %d (%v), want %d; output:\n%s", got, err, tt.exit, out)
			}
			for _, w := range tt.out {
				if !strings.Contains(out, w) {
					t.Errorf("output does not contain %q:\n%s", w, out)
				}
			}
			if tt.not != "" && strings.Contains(out, tt.not) {
				t.Errorf("output contains %q:\n%s", tt.not, out)
			}
			data, _ := json.Marshal(err)
			if !strings.Contains(string(data), tt.err) {
				t.Errorf("error %s does not contain %q", data, tt.err)
			}
		})
	}
}

func TestBuildWatchTimeout(t *testing.T) {
	srv := buildServer(t, map[int][]string{1: {"running"}})
	_, _, err := runRoot(t, srv.URL, "build", "watch", "1", "--timeout", "50ms")
	if got := cerr.ExitCodeFor(err); got != cerr.ExitTimeout {
		t.Fatalf("exit = %d (%v), want %d", got, err, cerr.ExitTimeout)
	}
}

// A mass rebuild queues more builds than fit on one page.
func TestBuildWatchFindsBuildsOnEveryPage(t *testing.T) {
	const total, page = 250, 100
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api_3/build/list":
			offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			items := []any{}
			for i := offset; i < min(offset+page, total); i++ {
				items = append(items, map[string]any{"id": total - i, "state": "pending"})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
		case "/api_3/build-chroot/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
		default:
			id, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/api_3/build/"))
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "state": "succeeded"})
		}
	}))
	t.Cleanup(srv.Close)
	for args, want := range map[string]int{"o/p": 250, "o/p --after 30": 220} {
		out, _, err := runRoot(t, srv.URL, append([]string{"build", "watch"}, strings.Fields(args)...)...)
		if got := strings.Count(out, ": succeeded"); err != nil || got != want {
			t.Errorf("%s: watched %d builds (%v), want %d", args, got, err, want)
		}
	}
}

func TestBuildWatchTimeoutNamesTheFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)
	_, _, err := runRoot(t, srv.URL, "build", "watch", "1", "--timeout", "100ms")
	if cerr.ExitCodeFor(err) != cerr.ExitTimeout || !strings.Contains(err.Error(), "last poll failed") {
		t.Errorf("err = %v, want a timeout naming the failed poll", err)
	}
}

// The MCP server handles one call at a time, so a watch must not run forever.
func TestMCPWatchHasATimeout(t *testing.T) {
	for _, l := range leafCommands(Root(NewApp())) {
		if l.path != "build watch" {
			continue
		}
		argv, err := mcpArgv(l, map[string]any{"args": "o/p"})
		if err != nil || !strings.Contains(strings.Join(argv, " "), "--timeout=10m") {
			t.Errorf("argv = %q, err = %v", argv, err)
		}
		argv, _ = mcpArgv(l, map[string]any{"args": "o/p", "timeout": "1h"})
		if got := strings.Join(argv, " "); strings.Contains(got, "10m") || !strings.Contains(got, "--timeout=1h") {
			t.Errorf("argv = %q, want the caller's timeout", argv)
		}
	}
}
