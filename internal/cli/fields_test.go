package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fieldsServer(t *testing.T) *httptest.Server {
	t.Helper()
	build := map[string]any{"id": 11008298, "state": "succeeded", "ownername": "o", "projectname": "p"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api_3/build/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{build}, "meta": map[string]any{"limit": 100}})
		case "/api_3/build-chroot/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
		case "/api_3/build/11008298":
			_ = json.NewEncoder(w).Encode(build)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFieldsProjectsEveryFormat(t *testing.T) {
	srv := fieldsServer(t)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"json list", []string{"build", "list", "o/p", "-n", "1", "-o", "json"}, "[\n  {\n    \"id\": 11008298,\n    \"state\": \"succeeded\"\n  }\n]\n"},
		{"json object", []string{"build", "get", "11008298", "-o", "json"}, "{\n  \"id\": 11008298,\n  \"state\": \"succeeded\"\n}\n"},
		{"jsonl", []string{"build", "list", "o/p", "-n", "1", "-o", "jsonl"}, "{\"id\":11008298,\"state\":\"succeeded\"}\n"},
		{"yaml", []string{"build", "list", "o/p", "-n", "1", "-o", "yaml"}, "- id: 11008298\n  state: succeeded\n"},
		{"table keeps the requested order", []string{"build", "list", "o/p", "-n", "1", "-o", "table"}, "STATE      ID\nsucceeded  11008298\n"},
		{"hand-printed human output", []string{"build", "get", "11008298", "-o", "table"}, "FIELD  VALUE\nstate  succeeded\nid     11008298\n"},
		{"events", []string{"build", "watch", "11008298", "-o", "jsonl"}, "{\"state\":\"succeeded\"}\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields := "state,id"
			if tt.name == "events" {
				fields = "state"
			}
			out, stderr, err := runRoot(t, srv.URL, append(tt.args, "--fields", fields)...)
			if err != nil {
				t.Fatal(err)
			}
			if out != tt.want {
				t.Errorf("output:\n%s\nwant:\n%s", out, tt.want)
			}
			if stderr != "" {
				t.Errorf("unexpected stderr: %s", stderr)
			}
		})
	}
}

// An unknown field must not fail the command: the same renderer reports the
// result of builds that were already submitted.
func TestFieldsUnknownWarns(t *testing.T) {
	srv := fieldsServer(t)
	out, stderr, err := runRoot(t, srv.URL, "build", "list", "o/p", "-n", "1", "--fields", "id,bogus")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"id": 11008298`) {
		t.Errorf("output lost the known field:\n%s", out)
	}
	if !strings.Contains(stderr, `unknown field "bogus"`) || !strings.Contains(stderr, "state") {
		t.Errorf("stderr should name the unknown field and list the known ones: %q", stderr)
	}
}

func TestFieldsOnWatchEvents(t *testing.T) {
	srv := buildServer(t, map[int][]string{1: {"succeeded"}})
	out, _, err := runRoot(t, srv.URL, "build", "watch", "1", "--fields", "build_id,state")
	if err != nil || strings.TrimSpace(out) != `{"build_id":1,"state":"succeeded"}` {
		t.Errorf("err = %v, output:\n%s", err, out)
	}
}
