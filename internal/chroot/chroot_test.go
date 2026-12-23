package chroot

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	cases := []struct {
		name        string
		distro, ver string
		arch        string
		wantErr     bool
	}{
		{"fedora-rawhide-x86_64", "fedora", "rawhide", "x86_64", false},
		{"fedora-42-x86_64", "fedora", "42", "x86_64", false},
		{"epel-9-x86_64", "epel", "9", "x86_64", false},
		{"centos-stream-10-x86_64", "centos-stream", "10", "x86_64", false},
		{"opensuse-leap-15.6-x86_64", "opensuse-leap", "15.6", "x86_64", false},
		{"malformed", "", "", "", true},
		{"noarch", "", "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.name)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Parse(%q) expected error, got %+v", tc.name, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q): %v", tc.name, err)
			}
			if got.Distro != tc.distro || got.Version != tc.ver || got.Arch != tc.arch {
				t.Errorf("Parse(%q) = %+v, want %s/%s/%s", tc.name, got, tc.distro, tc.ver, tc.arch)
			}
		})
	}
}

func TestClassify(t *testing.T) {
	// Pin "today" so EOL classification is deterministic.
	now = func() time.Time { return time.Date(2026, 8, 28, 0, 0, 0, 0, time.UTC) }
	defer func() { now = time.Now }()

	cases := []struct {
		name      string
		inCatalog bool
		want      State
	}{
		// 42 went EOL 2026-05-27.
		{"fedora-42-x86_64", true, Preserved},
		// 43 is EOL 2026-12-02, still active today.
		{"fedora-43-x86_64", true, Active},
		// rawhide never EOL.
		{"fedora-rawhide-x86_64", true, Active},
		// EPEL 8 EOL 2029.
		{"epel-8-x86_64", true, Active},
		// Not in the catalog is Deleted regardless of name.
		{"fedora-40-x86_64", false, Deleted},
		// Unknown release stays Active rather than being guessed EOL.
		{"fedora-99-x86_64", true, Active},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Classify(tc.name, tc.inCatalog); got != tc.want {
				t.Errorf("Classify(%q, %v) = %q, want %q", tc.name, tc.inCatalog, got, tc.want)
			}
		})
	}
}

func TestFedoraEOLBoundaries(t *testing.T) {
	defer func() { now = time.Now }()
	lastDay := map[string]time.Time{
		"41": time.Date(2025, 12, 15, 0, 0, 0, 0, time.UTC),
		"42": time.Date(2026, 5, 27, 0, 0, 0, 0, time.UTC),
		"43": time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
		"44": time.Date(2027, 6, 2, 0, 0, 0, 0, time.UTC),
		"45": time.Date(2027, 12, 8, 0, 0, 0, 0, time.UTC),
	}
	for version, day := range lastDay {
		name := "fedora-" + version + "-x86_64"
		now = func() time.Time { return day }
		if got := Classify(name, true); got != Active {
			t.Errorf("%s on its last day = %q, want active", name, got)
		}
		now = func() time.Time { return day.AddDate(0, 0, 1) }
		if got := Classify(name, true); got != Preserved {
			t.Errorf("%s the day after = %q, want preserved", name, got)
		}
	}
}
