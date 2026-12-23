package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abn/coprctl/internal/cerr"
	"github.com/abn/coprctl/internal/copr"
	"github.com/abn/coprctl/internal/mcp"
)

func toolNames(tier string) map[string]mcp.Tool {
	tools := map[string]mcp.Tool{}
	reg := &mcpRegistry{app: NewApp(), tier: tier}
	for _, tool := range reg.Tools() {
		tools[tool.Name] = tool
	}
	return tools
}

func TestMCPTiers(t *testing.T) {
	read, write, destructive := toolNames(tierRead), toolNames(tierWrite), toolNames(tierDestructive)
	tests := []struct {
		tool                     string
		read, write, destructive bool
	}{
		{"coprctl_build_get", true, true, true},
		{"coprctl_build_watch", true, true, true},
		{"coprctl_log_failures", true, true, true},
		{"coprctl_build_submit", false, true, true},
		{"coprctl_project_create", false, true, true},
		{"coprctl_apply", false, false, true},
		{"coprctl_auth_rotate", false, false, true},
		{"coprctl_project_delete", false, false, true},
		{"coprctl_integration_disable", false, false, true},
		// These read the terminal or would serve the protocol on itself.
		{"coprctl_mcp_serve", false, false, false},
		{"coprctl_auth_login", false, false, false},
		{"coprctl_config_import", false, false, false},
		{"coprctl_ui", false, false, false},
		// Local builds and files are part of the write tier the user opted into.
		{"coprctl_try", false, true, true},
		{"coprctl_build_srpm", false, true, true},
		{"coprctl_init", false, true, true},
	}
	for _, tt := range tests {
		_, r := read[tt.tool]
		_, w := write[tt.tool]
		_, d := destructive[tt.tool]
		if r != tt.read || w != tt.write || d != tt.destructive {
			t.Errorf("%s: read=%v write=%v destructive=%v, want %v %v %v", tt.tool, r, w, d, tt.read, tt.write, tt.destructive)
		}
	}
}

// Every entry must name a real command, or a rename would silently change the
// tier of a tool.
func TestMCPTierTableMatchesRegistry(t *testing.T) {
	leaves := map[string]bool{}
	for _, l := range leafCommands(Root(NewApp())) {
		leaves[l.path] = true
	}
	for path := range mcpTiers {
		if !leaves[path] {
			t.Errorf("mcpTiers names %q, which is not a command", path)
		}
	}
}

func TestMCPCallEnforcesTier(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a refused tool reached the server: %s %s", r.Method, r.URL.Path)
	}))
	defer srv.Close()
	app := NewApp()
	app.client = copr.New(srv.URL, nil)
	reg := &mcpRegistry{app: app, tier: tierRead}
	_, err := reg.Call("coprctl_project_delete", nil)
	if cerr.ExitCodeFor(err) != cerr.ExitPermission || !strings.Contains(err.Error(), "--allow-destructive") {
		t.Errorf("err = %v, want a refusal naming --allow-destructive", err)
	}
}
