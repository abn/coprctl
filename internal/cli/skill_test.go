package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestSkillInstallMutualExclusion(t *testing.T) {
	root := Root(NewApp())
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"skill", "install", "--global", "--target", "/tmp/skilltest"})
	err := root.ExecuteContext(t.Context())
	if err == nil {
		t.Fatal("expected error for --global with --target")
	}
	if !strings.Contains(err.Error(), "mutually exclusive") {
		t.Errorf("error = %q, want mention of mutual exclusivity", err)
	}
}

func TestSkillInstallGlobal(t *testing.T) {
	// Point HOME at a temp dir so the global install target is isolated.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	root := Root(NewApp())
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"skill", "install", "--global"})
	if err := root.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".agents", "skills")
	for _, name := range []string{"coprctl", "coprctl-debug"} {
		if _, err := os.Stat(filepath.Join(dir, name, "SKILL.md")); err != nil {
			t.Errorf("expected %s/SKILL.md, got %v", name, err)
		}
	}
}

// Every coprctl command line in a skill must parse: the command exists, takes
// that many arguments, and has the flags.
func TestSkillCommandsAreValid(t *testing.T) {
	inline := regexp.MustCompile("`(coprctl [^`]+)`")
	for _, name := range skillNames {
		content, err := renderSkill(name, NewApp())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(content, "{{") || strings.Contains(content, "\r") {
			t.Errorf("%s: unrendered placeholder or CRLF line endings", name)
		}
		body, _, _ := strings.Cut(content, "\n## Commands\n")
		var lines []string
		for _, line := range strings.Split(body, "\n") {
			if strings.HasPrefix(line, "coprctl ") {
				lines = append(lines, line)
			}
		}
		for _, m := range inline.FindAllStringSubmatch(strings.ReplaceAll(body, "```", ""), -1) {
			if !strings.Contains(m[1], "\n") && !strings.Contains(m[1], "RESOURCE VERB") {
				lines = append(lines, m[1])
			}
		}
		if len(lines) < 5 {
			t.Fatalf("%s: found only %d commands", name, len(lines))
		}
		for _, line := range lines {
			// Placeholders of typed flags need a value that parses.
			words := strings.Fields(strings.ReplaceAll(line, "--after ID", "--after 1"))[1:]
			cmd, args, err := Root(NewApp()).Find(words)
			if err != nil || cmd.HasSubCommands() {
				t.Errorf("%s: %q is not a command (%v)", name, line, err)
				continue
			}
			if err := cmd.ParseFlags(args); err != nil {
				t.Errorf("%s: %q: %v", name, line, err)
				continue
			}
			// Prose may name a command without its arguments.
			if rest := cmd.Flags().Args(); len(rest) > 0 || cmd.Flags().NFlag() > 0 {
				if err := cmd.ValidateArgs(rest); err != nil {
					t.Errorf("%s: %q: %v", name, line, err)
				}
			}
		}
	}
}

// Agent harnesses cut long descriptions, and hold every one in context.
func TestSkillDescriptions(t *testing.T) {
	for _, name := range skillNames {
		content, err := renderSkill(name, NewApp())
		if err != nil {
			t.Fatal(err)
		}
		d, err := skillDescription(content)
		if err != nil || !strings.HasPrefix(d, "Use ") || len(d) > 400 {
			t.Errorf("%s: description (%d characters, err %v) = %q", name, len(d), err, d)
		}
	}
}
