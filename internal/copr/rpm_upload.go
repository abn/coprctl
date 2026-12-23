package copr

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/abn/coprctl/internal/cerr"
)

// RpmUploadSubmit publishes already-built RPMs directly into the chosen
// chroots, skipping the SRPM build and dist-git import phases. Name, Version,
// Release, and Epoch identify the source package the RPMs were built from.
type RpmUploadSubmit struct {
	Owner, Project, Dir    string
	Name, Version, Release string
	Epoch                  *int
	RpmPaths               []string
	Chroots                []string
	// SHA256, when set, is the expected digest of the only RPM. It is compared
	// with the bytes that were packed, before the request is sent.
	SHA256 string
}

// UploadRpmBuild packs the RPMs into the tarball the endpoint expects and
// submits it. Unlike UploadBuild there is no json part: the endpoint parses the
// multipart form directly. Chroots repeat per field.
func (c *Client) UploadRpmBuild(ctx context.Context, in RpmUploadSubmit) (*Build, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fields := [][2]string{
		{"ownername", in.Owner},
		{"projectname", in.Project},
		{"name", in.Name},
		{"version", in.Version},
		{"release", in.Release},
	}
	if in.Epoch != nil {
		fields = append(fields, [2]string{"epoch", strconv.Itoa(*in.Epoch)})
	}
	if in.Dir != "" {
		fields = append(fields, [2]string{"project_dirname", dirnameFor(in.Project, in.Dir)})
	}
	for _, ch := range in.Chroots {
		fields = append(fields, [2]string{"chroots", ch})
	}
	for _, f := range fields {
		if err := mw.WriteField(f[0], f[1]); err != nil {
			return nil, err
		}
	}
	part, err := mw.CreateFormFile("tarball", in.Name+".tar.gz")
	if err != nil {
		return nil, err
	}
	if err := writeRpmTarball(part, in.RpmPaths, in.SHA256); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	resp, err := c.forTransfer().request(ctx, http.MethodPost, "/build/create/rpm-upload", nil, &buf, mw.FormDataContentType())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var b Build
	if err := decode(resp, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

// writeRpmTarball writes the upload payload: one top-level directory holding
// the RPMs and a sha256.json manifest, which the builder verifies.
func writeRpmTarball(w io.Writer, paths []string, want string) error {
	const top = "upload/"
	// RPM payloads are already compressed.
	gz, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: top, Mode: 0o755}); err != nil {
		return err
	}
	digests := make(map[string]string, len(paths))
	for _, p := range paths {
		name := filepath.Base(p)
		if _, dup := digests[name]; dup {
			return cerr.Usage(fmt.Sprintf("two RPMs share the file name %q", name))
		}
		digest, err := addFile(tw, top+name, p)
		if err != nil {
			return cerr.Config("cannot read RPM").Wrap(err)
		}
		if want != "" && !strings.EqualFold(digest, want) {
			return cerr.New("checksum_mismatch", cerr.ExitPrecondition,
				fmt.Sprintf("SHA256 mismatch for %q: expected %s, got %s", p, want, digest))
		}
		digests[name] = digest
	}
	sums, err := json.Marshal(digests)
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: top + "sha256.json", Mode: 0o644, Size: int64(len(sums))}); err != nil {
		return err
	}
	if _, err := tw.Write(sums); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// addFile copies the file at path into the archive and returns its SHA256.
func addFile(tw *tar.Writer, name, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644, Size: st.Size()}); err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tw, h), f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
