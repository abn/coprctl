package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abn/coprctl/internal/cerr"
	"github.com/abn/coprctl/internal/events"
)

// failureServer serves one chroot per entry; the value is the HTTP status its
// log is served with, and 0 means the chroot succeeded.
func failureServer(t *testing.T, chroots map[string]int) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api_3/build-chroot/list" {
			items := []map[string]any{}
			for name, status := range chroots {
				state := "failed"
				if status == 0 {
					state = "succeeded"
				}
				items = append(items, map[string]any{"name": name, "state": state, "result_url": srv.URL + "/" + name})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
			return
		}
		status := chroots[strings.Split(r.URL.Path, "/")[1]]
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		_, _ = w.Write(gzipped(t, "error: boom\n"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestLogFailuresExitCode(t *testing.T) {
	tests := []struct {
		name    string
		chroots map[string]int
		want    int
	}{
		{"every log gone", map[string]int{"a": 404, "b": 404}, cerr.ExitNotFound},
		{"logs unreachable", map[string]int{"a": 503, "b": 404}, cerr.ExitTransport},
		{"one log readable", map[string]int{"a": 200, "b": 404}, cerr.ExitOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := failureServer(t, tt.chroots)
			out, _, err := runRoot(t, srv.URL, "log", "failures", "7")
			if got := cerr.ExitCodeFor(err); got != tt.want {
				t.Fatalf("exit code = %d (%v), want %d", got, err, tt.want)
			}
			var got []map[string]any
			if jerr := json.Unmarshal([]byte(out), &got); jerr != nil || len(got) != 2 {
				t.Fatalf("want both failed chroots on stdout, got %v:\n%s", jerr, out)
			}
		})
	}
}

func TestLogFailuresNoFailedChroots(t *testing.T) {
	srv := failureServer(t, map[string]int{"a": 0})
	out, _, err := runRoot(t, srv.URL, "log", "failures", "7")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "[]" {
		t.Errorf("output = %q, want an empty list", out)
	}
}

// When the source build fails, Copr reports every chroot as failed without a
// result URL. Its log is next to the results of the chroots.
func TestLogFailuresOfSourceBuild(t *testing.T) {
	for _, tt := range []struct {
		name string
		id   string
		want int
		out  string
	}{
		{"readable", "7", cerr.ExitOK, "error: boom"},
		{"gone", "8", cerr.ExitNotFound, "not found"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api_3/build-chroot/list":
					_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{
						map[string]any{"name": "a", "state": "failed", "result_url": nil},
						map[string]any{"name": "b", "state": "failed", "result_url": nil},
					}})
				case "/api_3/build/7", "/api_3/build/8":
					_ = json.NewEncoder(w).Encode(map[string]any{"id": 7, "state": "failed", "projectname": "p",
						"project_dirname": "p:pr:1", "repo_url": srv.URL + "/results/o/p"})
				case "/results/o/p:pr:1/srpm-builds/00000007/builder-live.log.gz":
					_, _ = w.Write(gzipped(t, "error: boom\n"))
				default:
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(srv.Close)
			for _, format := range []string{"json", "yaml"} {
				out, _, err := runRoot(t, srv.URL, "log", "failures", tt.id, "-o", format)
				if got := cerr.ExitCodeFor(err); got != tt.want {
					t.Fatalf("exit code = %d (%v), want %d", got, err, tt.want)
				}
				if strings.Count(out, "srpm-builds") == 0 || !strings.Contains(out, tt.out) {
					t.Errorf("output does not show the source build log:\n%s", out)
				}
				if strings.Contains(out, "err:") {
					t.Errorf("-o %s printed the internal error:\n%s", format, out)
				}
			}
		})
	}
}

// Tailing a finished build prints its whole log and returns.
func TestLogTailOfFinishedBuild(t *testing.T) {
	const lines = 500
	log := gzipped(t, strings.Repeat("a line\n", lines))
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api_3/build-chroot/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{
				map[string]any{"name": "a", "state": "succeeded", "result_url": srv.URL + "/a"},
			}})
		case "/api_3/build/7":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 7, "state": "succeeded"})
		default:
			_, _ = w.Write(log)
		}
	}))
	t.Cleanup(srv.Close)
	out, _, err := runRoot(t, srv.URL, "log", "tail", "7")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(out, "a line"); got != lines {
		t.Errorf("printed %d of %d lines", got, lines)
	}
}

// The stream can end while lines are still queued.
func TestConsumeEventsDrainsTheQueue(t *testing.T) {
	const lines = 100
	ch := make(chan events.Event, lines)
	for range lines {
		ch <- events.Event{Kind: events.KindLogLine, Line: "a line"}
	}
	done := make(chan struct{})
	close(done)
	var out bytes.Buffer
	if err := consumeEvents(context.Background(), ch, done, "", nil, &out); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(out.String(), "a line"); got != lines {
		t.Errorf("printed %d of %d queued lines", got, lines)
	}
}
