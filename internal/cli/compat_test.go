package cli

import (
	"strings"
	"testing"
)

func TestMigrateArgv(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"list", "quadzero"}, "project list quadzero"},
		{[]string{"create", "quadzero/aetherpak", "--chroot", "fedora-42-x86_64"}, "project create quadzero/aetherpak --chroot fedora-42-x86_64"},
		{[]string{"buildscm", "quadzero/aetherpak", "--clone-url", "https://example.com"}, "build submit quadzero/aetherpak --source scm --clone-url https://example.com"},
		{[]string{"list-packages", "quadzero/aetherpak"}, "package list quadzero/aetherpak"},
		{[]string{"whoami"}, "auth status"},
		{[]string{"list-permissions", "quadzero/aetherpak"}, "project permission list quadzero/aetherpak"},
		{[]string{"download-build", "123"}, "build download 123"},
		{[]string{"mock-config", "quadzero/aetherpak", "fedora-42-x86_64"}, "project chroot get quadzero/aetherpak/fedora-42-x86_64"},
		{[]string{"new-webhook-secret", "quadzero/aetherpak"}, "integration rotate-secret quadzero/aetherpak"},
		{[]string{"build", "quadzero/aetherpak", "aetherpak-0.4.1-1.src.rpm"}, "build submit quadzero/aetherpak --source upload --upload aetherpak-0.4.1-1.src.rpm"},
		{[]string{"build", "quadzero/aetherpak", "--nowait", "pkg-1.0.src.rpm"}, "build submit quadzero/aetherpak --source upload --upload pkg-1.0.src.rpm"},
		{[]string{"build", "quadzero/aetherpak", "--chroot", "fedora-42-x86_64"}, "build submit quadzero/aetherpak --chroot fedora-42-x86_64"},
		{[]string{"uploadrpm", "quadzero/aetherpak", "pkg-1.0.src.rpm"}, "build submit quadzero/aetherpak --source upload --upload pkg-1.0.src.rpm"},
		{[]string{"build", "quadzero/aetherpak", "a.src.rpm", "b.src.rpm"}, ""},
		{[]string{"build", "quadzero/aetherpak", "pkg-1.0.x86_64.rpm"}, ""},
		{[]string{"build", "--nowait", "quadzero/aetherpak", "pkg-1.0.src.rpm"}, "build submit quadzero/aetherpak --source upload --upload pkg-1.0.src.rpm"},
		{[]string{"build", "--background", "-r", "fedora-42-x86_64", "quadzero/aetherpak", "pkg-1.0.src.rpm"}, "build submit quadzero/aetherpak --source upload --upload pkg-1.0.src.rpm --background --chroot fedora-42-x86_64"},
		{[]string{"build", "o/p", "https://example.com/a.src.rpm", "https://example.com/b.spec"}, "build submit o/p --source url --url https://example.com/a.src.rpm --url https://example.com/b.spec"},
		{[]string{"build", "o/p", "./foo.spec"}, ""},
		{[]string{"download-build", "7", "-r", "fedora-42-x86_64"}, "build download 7 --chroot fedora-42-x86_64"},
		{[]string{"build-package", "--name", "pkg", "-r", "fedora-42-x86_64", "o/p"}, "build rebuild o/p/pkg --chroot fedora-42-x86_64"},
		{[]string{"get-package", "o/p", "--name", "pkg", "--output-format", "json"}, "package get o/p/pkg --output json"},
		{[]string{"create", "o/p", "--chroot", "fedora-42-x86_64", "--enable-net", "on"}, "project create o/p --chroot fedora-42-x86_64 --enable-net"},
		{[]string{"modify", "o/p", "--enable-net", "off"}, "project edit o/p --enable-net=false"},
		{[]string{"delete-package", "o/p", "--name", "pkg"}, "package delete o/p/pkg --yes"},
		// coprctl has no such option, and must not suggest that it does.
		{[]string{"get-package", "--with-latest-build", "o/p", "--name", "pkg"}, ""},
		{[]string{"build-package", "--name", "pkg"}, ""},
		{[]string{"add-package-scm", "--clone-url", "https://example.com", "quadzero/aetherpak", "--name", "pkg"}, "package create quadzero/aetherpak/pkg --source scm --clone-url https://example.com"},
		{[]string{"modify", "quadzero/aetherpak", "--description", "it's new"}, `project edit quadzero/aetherpak --description 'it'\''s new'`},
		{[]string{"uploadrpm", "quadzero/aetherpak", "pkg.tar.gz", "--name", "pkg"}, ""},
		{[]string{"uploadrpm", "--nowait", "quadzero/aetherpak", "pkg.tar.gz"}, ""},
		{[]string{"nonsense-verb"}, ""},
	}
	for _, tt := range tests {
		got, err := migrateArgv(tt.args)
		if tt.want == "" {
			if err == nil {
				t.Errorf("migrateArgv(%v) expected error", tt.args)
			}
			continue
		}
		if err != nil {
			t.Errorf("migrateArgv(%v) error: %v", tt.args, err)
			continue
		}
		if got := strings.TrimPrefix(commandLine(got), "coprctl "); got != tt.want {
			t.Errorf("migrateArgv(%v) = %q, want %q", tt.args, got, tt.want)
		}
	}
}
