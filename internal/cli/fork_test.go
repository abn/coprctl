package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/abn/coprctl/internal/copr"
)

func TestProjectForkFlags(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body)
		io.WriteString(w, "{}")
	}))
	defer srv.Close()
	app := NewApp()
	app.client = copr.New(srv.URL, nil)
	cmd := newProjectCmd(app)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"fork", "src/proj", "dst/renamed", "--yes", "--confirm", "--all-builds"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"name": "renamed", "ownername": "dst", "confirm": true, "fork_all": true}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("body = %v, want %v", body, want)
	}
}
