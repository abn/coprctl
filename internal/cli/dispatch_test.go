package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abn/coprctl/internal/cerr"
)

// readOnlyServer answers the reads these tests need, records them, and fails on
// any write.
func readOnlyServer(t *testing.T, paths *[]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected write: %s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		*paths = append(*paths, strings.TrimSpace(strings.Join([]string{
			strings.TrimPrefix(r.URL.Path, "/api_3"), q.Get("ownername"), q.Get("projectname")}, " ")))
		switch r.URL.Path {
		case "/api_3/build/7":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 7, "state": "succeeded"})
		case "/api_3/build/8":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 8, "state": "failed"})
		case "/api_3/package/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{"id": 1, "name": "x"}}})
		case "/api_3/project/":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "name": "x"})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

type usageCase struct {
	args string
	want string // in the message or hint
}

// checkUsageErrors runs command lines that must exit 2 without any request.
func checkUsageErrors(t *testing.T, tests []usageCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			var paths []string
			srv := readOnlyServer(t, &paths)
			_, _, err := runRoot(t, srv.URL, strings.Fields(tt.args)...)
			if got := cerr.ExitCodeFor(err); got != cerr.ExitUsage {
				t.Fatalf("exit = %d (%v), want %d", got, err, cerr.ExitUsage)
			}
			data, _ := json.Marshal(err)
			if !strings.Contains(string(data), tt.want) {
				t.Errorf("error %s does not mention %q", data, tt.want)
			}
			if strings.Contains(string(data), "--yes") {
				t.Errorf("error confirms on the caller's behalf: %s", data)
			}
			if len(paths) != 0 {
				t.Errorf("made requests: %q", paths)
			}
		})
	}
}

func TestUsageErrors(t *testing.T) {
	checkUsageErrors(t, []usageCase{
		{"build lst", "coprctl build list"},
		{"build bogus", "coprctl build --help"},
		{"bogus", "coprctl --help"},
		{"build list", "accepts 1 arg"},
		{"build list o/p --bogus", "unknown flag"},
		{"build get a,b", "unrecognized reference"},
		{"build watch a,b", "unrecognized reference"},
		{"build rebuild a,b", "unrecognized reference"},
		{"build reproduce a,b", "unrecognized reference"},
		{"project get a,b", "unrecognized reference"},
		{"project chroot get a,b", "unrecognized reference"},
		{"log tail a,b", "unrecognized reference"},
		{"log tail o/p", "build id"},
	})
}

func TestBareGroupPrintsHelp(t *testing.T) {
	for _, args := range [][]string{nil, {"build"}} {
		out, _, err := runRoot(t, "http://127.0.0.1:0", args...)
		if err != nil || !strings.Contains(out, "Usage:") {
			t.Errorf("%v: err = %v, output:\n%s", args, err, out)
		}
	}
}

type readCase struct {
	args string
	path string // of the first request, with the owner and project it names
	exit int
}

// checkReads runs command lines that must reach the server with path.
func checkReads(t *testing.T, tests []readCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			var paths []string
			srv := readOnlyServer(t, &paths)
			_, _, err := runRoot(t, srv.URL, strings.Fields(tt.args)...)
			if got := cerr.ExitCodeFor(err); got != tt.exit {
				t.Fatalf("exit = %d (%v), want %d", got, err, tt.exit)
			}
			if len(paths) == 0 || paths[0] != tt.path {
				t.Errorf("requests = %q, want the first to be %q", paths, tt.path)
			}
		})
	}
}

func TestStatusOfBuild(t *testing.T) {
	checkReads(t, []readCase{
		{"build status 7", "/build/7", 0},
		{"build show 7", "/build/7", 0},
		{"status 7", "/build/7", 0},
		{"status 8", "/build/8", cerr.ExitBuildFailed},
		{"status 8 --quiet", "/build/8", cerr.ExitBuildFailed},
	})
}

func TestCoprCliReadsRun(t *testing.T) {
	checkReads(t, []readCase{
		{"list-builds o/p", "/build/list o p", 0},
		{"list-builds --output-format json o/p", "/build/list o p", 0},
		{"get-package --name x o/p", "/package/list o p", 0},
		{"get-package o/p --name=x --output-format=text-row", "/package/list o p", 0},
		{"--config /nonexistent list-packages o/p", "/package/list o p", 0},
		{"get o/p", "/project/ o p", 0},
	})
}

// Writes name the replacement and do nothing. --yes stays the caller's.
func TestCoprCliWritesAreExplained(t *testing.T) {
	checkUsageErrors(t, []usageCase{
		{"delete-build 7", "coprctl build delete 7"},
		{"build-package --name x o/p --nowait", "coprctl build rebuild o/p/x"},
		{"buildscm o/p --clone-url https://example.org/x.git", "coprctl build submit o/p --source scm --clone-url https://example.org/x.git"},
		{"build o/p x.src.rpm", "coprctl build submit o/p --source upload --upload x.src.rpm"},
		{"build o/p https://example.org/x.src.rpm", "coprctl build submit o/p --source url --url https://example.org/x.src.rpm"},
		{"create o/p --unlisted-on-hp maybe --bogus", "coprctl project create --help"},
	})
}

func TestCoprCliVerbHelp(t *testing.T) {
	out, _, err := runRoot(t, "http://127.0.0.1:0", "list-builds", "--help")
	if err != nil || !strings.Contains(out, "coprctl build list") {
		t.Errorf("err = %v, output:\n%s", err, out)
	}
}

// Every migration target must be a real command.
func TestMigrationTargetsExist(t *testing.T) {
	paths := map[string]bool{}
	for _, l := range leafCommands(Root(NewApp())) {
		paths[l.path] = true
	}
	for verb, target := range migrationTable {
		if !paths[targetPath(target)] {
			t.Errorf("%s maps to %q, which is not a command", verb, target)
		}
	}
}
