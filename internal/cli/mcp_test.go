package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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

// callMCP sends one tools/call through a real server and returns the result.
func callMCP(t *testing.T, url, tier, params string) (text string, isError bool) {
	t.Helper()
	isolateConfig(t)
	t.Setenv("COPRCTL_INTERVAL", "5ms")
	app := NewApp()
	app.client = copr.New(url, nil)
	reg := &mcpRegistry{app: app, tier: tier}
	var out bytes.Buffer
	srv := &mcp.Server{
		In:  strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` + params + "}\n"),
		Out: &out, Reg: reg, Call: reg.Call,
	}
	if err := srv.Serve(); err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Result struct {
			IsError bool                `json:"isError"`
			Content []map[string]string `json:"content"`
		} `json:"result"`
		Error any `json:"error"`
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	if resp.Error != nil {
		t.Fatalf("protocol error: %s", out.String())
	}
	for _, c := range resp.Result.Content {
		text += c["text"]
	}
	return text, resp.Result.IsError
}

// A warning must not end up in front of the JSON a client parses.
func TestMCPCallKeepsWarningsApart(t *testing.T) {
	app := NewApp()
	app.client = copr.New(fieldsServer(t).URL, nil)
	blocks, err := (&mcpRegistry{app: app, tier: tierRead}).Call("coprctl_build_get",
		map[string]any{"args": "11008298", "fields": "state,bogus"})
	if err != nil || len(blocks) != 2 || !json.Valid([]byte(blocks[0])) || !strings.Contains(blocks[1], "bogus") {
		t.Errorf("err = %v, blocks = %q", err, blocks)
	}
}

func TestMCPToolSchemas(t *testing.T) {
	tools := toolNames(tierDestructive)
	schema := func(name string) (map[string]any, []string) {
		s := tools[name].InputSchema
		required, _ := s["required"].([]string)
		return s["properties"].(map[string]any), required
	}

	props, required := schema("coprctl_build_get")
	args, ok := props["args"].(map[string]any)
	if !ok || !strings.Contains(args["description"].(string), "BUILD_ID") {
		t.Errorf("build get args = %v, want a description naming BUILD_ID", props["args"])
	}
	if !slices.Equal(required, []string{"args"}) {
		t.Errorf("build get required = %v, want args", required)
	}

	props, _ = schema("coprctl_build_list")
	if got := props["limit"].(map[string]any)["type"]; got != "integer" {
		t.Errorf("build list limit type = %v, want integer", got)
	}
	if _, ok := props["fields"]; !ok {
		t.Error("build list does not offer fields")
	}

	props, _ = schema("coprctl_build_submit")
	if got := props["chroot"].(map[string]any)["type"]; got != "array" {
		t.Errorf("build submit chroot type = %v, want array", got)
	}

	props, required = schema("coprctl_doctor")
	if _, ok := props["args"]; ok || len(required) != 0 {
		t.Errorf("doctor takes no arguments, got %v required %v", props, required)
	}

	// Secrets, file writes from the read tier, and endless calls stay in the terminal.
	for tool, flags := range map[string][]string{
		"coprctl_integration_url": {"reveal"},
		"coprctl_auth_rotate":     {"reveal"},
		"coprctl_export":          {"output"},
		"coprctl_log_tail":        {"follow"},
	} {
		props, _ := schema(tool)
		for _, flag := range flags {
			if props[flag] != nil {
				t.Errorf("%s offers %s", tool, flag)
			}
		}
	}
	// A hidden flag that no longer exists would hide nothing after a rename.
	for _, l := range leafCommands(Root(NewApp())) {
		for _, flag := range mcpHiddenFlags[l.path] {
			if l.cmd.Flag(flag) == nil {
				t.Errorf("mcpHiddenFlags names --%s, which %q does not have", flag, l.path)
			}
		}
	}
}

func TestMCPCallParsesArguments(t *testing.T) {
	srv := fieldsServer(t)
	for _, params := range []string{
		`{"name":"coprctl_build_get","arguments":{"args":["11008298"],"fields":"state"}}`,
		`{"name":"coprctl_build_get","arguments":{"args":"11008298","fields":"state"}}`,
		// A large number must not turn into 1.1008298e+07.
		`{"name":"coprctl_build_get","arguments":{"args":[11008298],"fields":"state"}}`,
	} {
		text, isError := callMCP(t, srv.URL, tierRead, params)
		if isError || strings.Join(strings.Fields(text), "") != `{"state":"succeeded"}` {
			t.Errorf("%s\nisError=%v text=%s", params, isError, text)
		}
	}
}

func TestMCPCallReportsFailures(t *testing.T) {
	srv := buildServer(t, map[int][]string{2: {"failed"}})
	tests := []struct {
		name, params string
		want         []string
	}{
		{"keeps the output of a failed command", `{"name":"coprctl_build_watch","arguments":{"args":["2"]}}`,
			[]string{"build 2: failed", `"code":"build_failed"`, `"exit_code":4`}},
		{"missing positional", `{"name":"coprctl_build_get","arguments":{}}`, []string{"accepts 1 arg"}},
		{"unknown argument", `{"name":"coprctl_build_get","arguments":{"id":"2"}}`, []string{`unknown argument`, "args"}},
		{"hidden flag", `{"name":"coprctl_integration_url","arguments":{"args":["o/p"],"reveal":true}}`, []string{"unknown argument"}},
		{"flag smuggled as a positional", `{"name":"coprctl_integration_url","arguments":{"args":["o/p","--reveal"]}}`, []string{"accepts 1 arg"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, isError := callMCP(t, srv.URL, tierRead, tt.params)
			if !isError {
				t.Fatalf("want isError, got: %s", text)
			}
			for _, w := range tt.want {
				if !strings.Contains(text, w) {
					t.Errorf("text %q does not contain %q", text, w)
				}
			}
		})
	}
}

// The server's own --profile must survive building a fresh command tree for
// each call.
func TestRootKeepsProfile(t *testing.T) {
	app := NewApp()
	app.profile = "staging"
	Root(app)
	if app.profile != "staging" {
		t.Errorf("profile = %q, want staging", app.profile)
	}
}
