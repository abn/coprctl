package cli

import (
	"fmt"
	"strings"

	"github.com/abn/coprctl/internal/cerr"
	"github.com/abn/coprctl/internal/copr"
	"github.com/abn/coprctl/internal/rpmfile"
)

// rpmUploadFromFiles validates the RPMs locally and fills the submission with
// the source package they were built from. digest, when set, is the expected
// SHA256 of the only RPM.
func rpmUploadFromFiles(paths []string, digest string) (copr.RpmUploadSubmit, error) {
	in := copr.RpmUploadSubmit{RpmPaths: paths}
	if digest != "" {
		if len(paths) != 1 {
			return in, cerr.Usage("--sha256 needs exactly one --rpm")
		}
		in.SHA256 = digest
	}
	for i, p := range paths {
		if strings.HasSuffix(p, ".src.rpm") || strings.HasSuffix(p, ".nosrc.rpm") {
			return in, cerr.Usage(fmt.Sprintf("%q is a source RPM; submit it with --source upload --upload", p))
		}
		if !strings.HasSuffix(p, ".rpm") {
			return in, cerr.Usage(fmt.Sprintf("%q does not have an .rpm file name", p))
		}
		r, err := rpmfile.Open(p)
		if err != nil {
			return in, err
		}
		name, version, release := r.SourceNVR()
		if i == 0 {
			in.Name, in.Version, in.Release, in.Epoch = name, version, release, r.Epoch
			continue
		}
		if name != in.Name || version != in.Version || release != in.Release {
			return in, cerr.Usage(fmt.Sprintf("%q was built from %s-%s-%s, not %s-%s-%s; submit each source package separately",
				p, name, version, release, in.Name, in.Version, in.Release))
		}
	}
	return in, nil
}
