package cli

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// prepareSpecDir returns a build directory containing a sanitized spec and the
// surrounding sources. When the spec has no rpmbuild-breaking annotations, it
// returns the original directory unchanged. Otherwise it stages a copy in a
// temp dir with the annotation stripped, so release-tooling markers such as
// `# x-release-please-version` never reach rpmbuild while the on-disk spec is
// left untouched. The caller must remove the returned dir when non-empty.
func prepareSpecDir(spec string, warn io.Writer) (string, error) {
	data, err := os.ReadFile(spec)
	if err != nil {
		return "", err
	}
	hasAnnotation := false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "# x-release-please-version") {
			hasAnnotation = true
			break
		}
	}
	if !hasAnnotation {
		return filepath.Dir(spec), nil
	}

	src := filepath.Dir(spec)
	root, err := os.OpenRoot(src)
	if err != nil {
		return "", err
	}
	defer root.Close()
	stage, err := os.MkdirTemp("", "coprctl-srpm-*")
	if err != nil {
		return "", err
	}
	// Copy every entry except the spec files; the sanitized spec replaces them.
	entries, err := os.ReadDir(src)
	if err != nil {
		os.RemoveAll(stage)
		return "", err
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".spec") {
			continue
		}
		if err := copyTree(root, e.Name(), filepath.Join(stage, e.Name()), warn); err != nil {
			os.RemoveAll(stage)
			return "", err
		}
	}
	// Write the sanitized spec (strip the release-please annotation).
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if idx := strings.Index(line, "# x-release-please-version"); idx >= 0 {
			lines[i] = strings.TrimSpace(line[:idx])
		}
	}
	specName := filepath.Base(spec)
	if err := os.WriteFile(filepath.Join(stage, specName), []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		os.RemoveAll(stage)
		return "", err
	}
	return stage, nil
}

// copyTree copies a file or directory of root recursively. Symlinks leading out
// of root are left out, so host files cannot end up in an uploaded SRPM.
func copyTree(root *os.Root, name, dst string, warn io.Writer) error {
	info, err := root.Stat(name)
	if err != nil {
		if link, lerr := root.Lstat(name); lerr == nil && link.Mode()&fs.ModeSymlink != 0 {
			fmt.Fprintf(warn, "warning: skipping symlink %s: its target is missing or outside the spec directory\n", name)
			return nil
		}
		return err
	}
	if info.IsDir() {
		if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
			return err
		}
		entries, err := fs.ReadDir(root.FS(), filepath.ToSlash(name))
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyTree(root, filepath.Join(name, e.Name()), filepath.Join(dst, e.Name()), warn); err != nil {
				return err
			}
		}
		return nil
	}
	return copyFile(root, name, dst, info.Mode().Perm())
}

func copyFile(root *os.Root, name, dst string, perm os.FileMode) error {
	in, err := root.Open(name)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
