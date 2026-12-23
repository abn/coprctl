package manifest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/abn/coprctl/internal/copr"
)

func TestRuntimeDependencies(t *testing.T) {
	const declared = "https://repo.example.com/a/"
	m := &Manifest{Metadata: Metadata{Owner: "o", Name: "p"},
		Spec: Spec{Settings: Settings{RuntimeDependencies: []string{declared}}}}

	cases := []struct {
		name       string
		project    map[string]any
		wantDiffs  []Diff
		wantExport []string
	}{
		{"in sync", map[string]any{"runtime_dependencies": []string{declared}}, nil, []string{declared}},
		{"drift", map[string]any{"runtime_dependencies": []string{}},
			[]Diff{{Path: "spec.settings.runtimeDependencies", Manifest: declared, Live: "(absent)"}}, []string{}},
		{"not reported by the instance", map[string]any{}, nil, nil},
		{"sorted export", map[string]any{"runtime_dependencies": []string{"https://z/", declared}},
			[]Diff{{Path: "spec.settings.runtimeDependencies", Manifest: "(absent)", Live: "https://z/"}},
			[]string{declared, "https://z/"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api_3/project/":
					json.NewEncoder(w).Encode(tc.project)
				default:
					json.NewEncoder(w).Encode(map[string]any{})
				}
			}))
			defer srv.Close()
			c := copr.New(srv.URL, nil)

			diffs, err := m.DiffAgainst(context.Background(), c)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(diffs, tc.wantDiffs) {
				t.Errorf("diffs = %+v, want %+v", diffs, tc.wantDiffs)
			}
			exported, err := ExportFromLive(context.Background(), c, "o", "p")
			if err != nil {
				t.Fatal(err)
			}
			if got := exported.Spec.Settings.RuntimeDependencies; !reflect.DeepEqual(got, tc.wantExport) {
				t.Errorf("export = %#v, want %#v", got, tc.wantExport)
			}
		})
	}
}
