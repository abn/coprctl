package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRootVersionFlagsAndSubcommand(t *testing.T) {
	want := "coprctl " + version + " (commit " + commit + ", built " + date + ")\n"
	for _, args := range [][]string{{"--version"}, {"-v"}, {"version"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			app := NewApp()
			root := Root(app)
			var buf bytes.Buffer
			root.SetOut(&buf)
			root.SetErr(&buf)
			root.SetArgs(args)
			if err := root.Execute(); err != nil {
				t.Fatalf("Execute(%v) error: %v (output: %q)", args, err, buf.String())
			}
			if got := buf.String(); got != want {
				t.Errorf("Execute(%v) = %q, want %q", args, got, want)
			}
		})
	}
	t.Run("subcommand rejects -v", func(t *testing.T) {
		app := NewApp()
		root := Root(app)
		var buf bytes.Buffer
		root.SetOut(&buf)
		root.SetErr(&buf)
		root.SetArgs([]string{"build", "list", "-v"})
		if err := root.Execute(); err == nil {
			t.Fatal("expected build list -v to fail because -v is local to root")
		}
	})
}
