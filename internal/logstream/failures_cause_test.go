package logstream

import (
	"context"
	"strings"
	"testing"
)

// mockEpilogue is what mock and Copr print after rpmbuild has already failed.
const mockEpilogue = `Finish: rpmbuild hello-1.0-1.fc44.src.rpm
Finish: build phase for hello-1.0-1.fc44.src.rpm
INFO: chroot_scan: 1 files copied to /var/lib/copr-rpmbuild/results/chroot_scan
/bin/tar: Removing leading ` + "`/'" + ` from member names
ERROR: Exception(/var/lib/copr-rpmbuild/results/hello-1.0-1.fc44.src.rpm) Config(fedora-44-x86_64) 0 minutes 20 seconds
INFO: Results and/or logs in: /var/lib/copr-rpmbuild/results
INFO: Cleaning up build root ('cleanup_on_failure=True')
Start: clean chroot
INFO: unmounting tmpfs.
Finish: clean chroot
ERROR: Command failed: 
 # /usr/bin/systemd-nspawn -q -M 0 -D /var/lib/mock/root -a -u mockbuild

Copr build error: Build failed
`

func TestExtractRegionShowsCause(t *testing.T) {
	noise := strings.Repeat("+ noise\n", 60)
	tests := []struct {
		name string
		log  string
		want string
	}{
		{
			name: "missing file listed under the rpm summary",
			log: noise + "Processing files: hello-1.0-1.fc44.x86_64\n\nRPM build errors:\n" +
				"error: File not found: /BUILDROOT/usr/bin/hello\n    File not found: /BUILDROOT/usr/bin/hello\n" + mockEpilogue,
			want: "error: File not found: /BUILDROOT/usr/bin/hello",
		},
		{
			name: "error printed before the rpm summary",
			log: noise + "error: Directory not found: /BUILDROOT/usr/lib64/hello\n\nRPM build errors:\n" +
				"    Directory not found: /BUILDROOT/usr/lib64/hello\n" + mockEpilogue,
			want: "error: Directory not found: /BUILDROOT/usr/lib64/hello",
		},
		{
			name: "compiler error far above the scriptlet exit status",
			log: "Executing(%prep): /bin/sh -e /var/tmp/rpm-tmp.a\nconftest.c:1:1: error: probe\n" +
				"Executing(%build): /bin/sh -e /var/tmp/rpm-tmp.b\n" + noise +
				"main.c:4:2: error: 'x' undeclared\n" + noise +
				"error: Bad exit status from /var/tmp/rpm-tmp.b (%build)\n\nRPM build errors:\n" +
				"    Bad exit status from /var/tmp/rpm-tmp.b (%build)\n" + mockEpilogue,
			want: "main.c:4:2: error: 'x' undeclared",
		},
		{
			name: "scriptlet failure without a recognised error",
			log: "Executing(%check): /bin/sh -e /var/tmp/rpm-tmp.c\n" + noise + "assertion broke here\n" +
				"error: Bad exit status from /var/tmp/rpm-tmp.c (%check)\n\nRPM build errors:\n" +
				"    Bad exit status from /var/tmp/rpm-tmp.c (%check)\n" + mockEpilogue,
			want: "assertion broke here",
		},
		{
			name: "copr timeout",
			log:  "error: failed to open /usr/lib/group for id/name lookup\n" + noise + " !! Copr timeout => sending INT\nCopr build error: Build failed\n",
			want: " !! Copr timeout => sending INT",
		},
		{
			name: "unresolvable build dependency",
			log: "error: failed to open /usr/lib/group for id/name lookup\n" + noise + noise +
				"No matching package to install: 'hello-devel'\nError: Some packages could not be found.\n" +
				mockEpilogue[strings.Index(mockEpilogue, "ERROR: Exception"):],
			want: "No matching package to install: 'hello-devel'",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := serveGzipLog(t, tt.log)
			region, err := extractRegion(context.Background(), srv.Client(), srv.URL+"/builder-live.log.gz", 1, "c1", "failed")
			if err != nil {
				t.Fatalf("extract: %v", err)
			}
			got := strings.Join(region.Lines, "\n")
			if !strings.Contains(got, tt.want) {
				t.Errorf("region misses the cause %q, got:\n%s", tt.want, got)
			}
			if strings.Contains(got, "Finish: rpmbuild") || strings.Contains(got, "unmounting tmpfs") {
				t.Errorf("region includes mock cleanup:\n%s", got)
			}
			if len(region.Lines) > 40 {
				t.Errorf("region has %d lines, want a bounded extract", len(region.Lines))
			}
		})
	}
}

// Mock prints the detail of a failed buildroot setup after "Command failed".
func TestExtractRegionKeepsDetailAfterCommandFailed(t *testing.T) {
	srv := serveGzipLog(t, strings.Repeat("noise\n", 60)+
		"ERROR: Command failed: \n # /usr/bin/dnf5 install @buildsys-build\nCould not resolve host\n\nCopr build error: Build failed\n")
	region, err := extractRegion(context.Background(), srv.Client(), srv.URL+"/builder-live.log.gz", 1, "c1", "failed")
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if got := strings.Join(region.Lines, "\n"); !strings.Contains(got, "Could not resolve host") {
		t.Errorf("region misses the detail, got:\n%s", got)
	}
}
