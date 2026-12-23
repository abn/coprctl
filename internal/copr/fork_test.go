package copr

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestForkProjectPayload(t *testing.T) {
	var body map[string]any
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api_3/project/fork/src/proj" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		body = map[string]any{}
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusOK)
	})
	c := New(srv.URL, TokenAuth("l", "t"))

	if err := c.ForkProject(context.Background(), "src", "proj", "dst", "renamed"); err != nil {
		t.Fatalf("fork: %v", err)
	}
	// The fork form reads "name" and defaults it to the source project name.
	if body["name"] != "renamed" || body["ownername"] != "dst" {
		t.Errorf("body = %v, want name=renamed ownername=dst", body)
	}
}
