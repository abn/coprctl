package cli

import (
	"strings"
	"testing"
)

func TestLoginIsMaskedWithoutReveal(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("COPRCTL_LOGIN", "l0gin-half")
	t.Setenv("COPRCTL_TOKEN", "t0ken-half")
	t.Setenv("COPRCTL_USERNAME", "someone")
	srv := buildServer(t, nil)
	for _, format := range []string{"json", "yaml", "table"} {
		for _, args := range [][]string{{"config", "show"}, {"config", "show", "--fields", "login"}, {"auth", "status"}} {
			out, _, _ := runRoot(t, srv.URL, append(args, "-o", format)...)
			if out == "" || strings.Contains(out, "l0gin-half") || strings.Contains(out, "t0ken-half") {
				t.Errorf("%v -o %s printed a credential, or nothing:\n%s", args, format, out)
			}
		}
		out, _, err := runRoot(t, srv.URL, "config", "show", "--reveal", "-o", format)
		if err != nil || !strings.Contains(out, "l0gin-half") {
			t.Errorf("config show --reveal -o %s hid the login (%v):\n%s", format, err, out)
		}
	}
}

func TestConfigShowOverMCPNeverReveals(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("COPRCTL_LOGIN", "l0gin-half")
	t.Setenv("COPRCTL_TOKEN", "t0ken-half")
	t.Setenv("COPRCTL_USERNAME", "someone")
	for _, tt := range []struct {
		arguments string
		refused   bool
	}{
		{`{}`, false},
		{`{"reveal":true}`, true},
		{`{"args":["--reveal"]}`, true},
	} {
		text, isError := callMCP(t, "http://127.0.0.1:0", tierDestructive, `{"name":"coprctl_config_show","arguments":`+tt.arguments+`}`)
		if isError != tt.refused {
			t.Errorf("%s: isError = %v, want %v: %s", tt.arguments, isError, tt.refused, text)
		}
		if !tt.refused && !strings.Contains(text, "someone") {
			t.Errorf("%s: no configuration in %s", tt.arguments, text)
		}
		if strings.Contains(text, "l0gin-half") || strings.Contains(text, "t0ken-half") {
			t.Errorf("%s: printed a credential: %s", tt.arguments, text)
		}
	}
}
