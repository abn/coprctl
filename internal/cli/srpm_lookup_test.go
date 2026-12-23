package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSRPMLookupStaysInTheSpecDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges")
	}
	outside := t.TempDir()
	private := filepath.Join(outside, "private.src.rpm")
	if err := os.WriteFile(private, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"x.src.rpm":           private,
		".rpmbuild/x.src.rpm": private,
		".rpmbuild":           outside,
		".rpmbuild/SRPMS":     outside,
	} {
		t.Run(link, func(t *testing.T) {
			dir := t.TempDir()
			spec := filepath.Join(dir, "pkg.spec")
			if err := os.WriteFile(spec, []byte("Version: 1.0 # x-release-please-version\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, link)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
			if got, err := findSRPM(dir); err == nil {
				t.Errorf("found %s", got)
			}
			var warnings bytes.Buffer
			stage, err := prepareSpecDir(spec, &warnings)
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(stage)
			if !strings.Contains(warnings.String(), filepath.FromSlash(link)) {
				t.Errorf("warnings do not name %s: %q", link, warnings.String())
			}
			if got, err := findSRPM(stage); err == nil {
				t.Errorf("staged copy provides %s", got)
			}

			built := filepath.Join(dir, "built.src.rpm")
			if err := os.WriteFile(built, []byte("built"), 0o644); err != nil {
				t.Fatal(err)
			}
			old := time.Now().Add(-time.Hour)
			if err := os.Chtimes(built, old, old); err != nil {
				t.Fatal(err)
			}
			if got, err := findSRPM(dir); err != nil || got != built {
				t.Errorf("findSRPM = %q, %v, want %q", got, err, built)
			}
		})
	}
}

func TestPrepareSpecDirKeepsInternalSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges")
	}
	dir := t.TempDir()
	spec := filepath.Join(dir, "pkg.spec")
	for path, body := range map[string]string{spec: "Version: 1.0 # x-release-please-version\n", filepath.Join(dir, "real.patch"): "patch"} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("real.patch", filepath.Join(dir, "link.patch")); err != nil {
		t.Fatal(err)
	}
	stage, err := prepareSpecDir(spec, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(stage)
	if got, err := os.ReadFile(filepath.Join(stage, "link.patch")); err != nil || string(got) != "patch" {
		t.Errorf("link.patch = %q, %v", got, err)
	}
}

func TestFindSRPMPrefersTheNewestWithinASecond(t *testing.T) {
	dir := t.TempDir()
	base := time.Unix(1_700_000_000, 0)
	for name, offset := range map[string]time.Duration{
		"a.src.rpm":           100 * time.Millisecond,
		".rpmbuild/z.src.rpm": 600 * time.Millisecond,
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, base.Add(offset), base.Add(offset)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := findSRPM(dir)
	if err != nil || filepath.Base(got) != "z.src.rpm" {
		t.Errorf("findSRPM = %q, %v, want the newer z.src.rpm", got, err)
	}
}
