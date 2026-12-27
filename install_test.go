// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// installerCurl and installerWget answer as the programs do. They know the page
// of the newest release and its files, and refuse every other address.
const (
	installerCurl = `#!/bin/sh
for address; do :; done
case "$*" in
  *' https://github.com/changkun/wallfacer/releases/latest')
    [ -n "$INSTALL_TEST_PAGE" ] || { echo 'curl: (22) The requested URL returned error: 503' >&2; exit 22; }
    printf '%s' "$INSTALL_TEST_PAGE" ;;
  *' https://github.com/changkun/wallfacer/releases/download/'*' -o '*)
    printf 'fake binary' > "$address" ;;
  *) echo "curl: (22) refused: $*" >&2; exit 22 ;;
esac
`
	installerWget = `#!/bin/sh
for address; do :; done
case "$*" in
  *' https://github.com/changkun/wallfacer/releases/latest')
    [ -n "$INSTALL_TEST_PAGE" ] || exit 8
    printf '  HTTP/1.1 302 Found\r\n  Location: %s\r\n  HTTP/1.1 200 OK\r\n' "$INSTALL_TEST_PAGE" >&2 ;;
  *' https://github.com/changkun/wallfacer/releases/download/'*' -O '*)
    printf 'fake binary' > "$address" ;;
  *) echo "wget: refused: $*" >&2; exit 8 ;;
esac
`
)

// TestInstaller runs install.sh with a curl or a wget that asks nobody, and
// with no other program for downloads in reach.
func TestInstaller(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("installer requires a POSIX shell")
	}
	const releases = "https://github.com/changkun/wallfacer/releases"
	_, source, _, _ := runtime.Caller(0)
	for program, body := range map[string]string{"curl": installerCurl, "wget": installerWget} {
		for name, test := range map[string]struct {
			page, version string // where the newest release is, and the one asked for
			want          string // the version that is installed, none if it fails
		}{
			"the newest release":     {page: releases + "/tag/v9.8.7", want: "v9.8.7"},
			"a certain release":      {version: "v1.2.3-beta", want: "v1.2.3-beta"},
			"GitHub does not answer": {},
			"there is no release":    {page: releases},
		} {
			t.Run(program+"/"+name, func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				tools := filepath.Join(dir, "tools")
				if err := os.Mkdir(tools, 0o755); err != nil {
					t.Fatal(err)
				}
				for _, tool := range []string{"sh", "uname", "sed", "tr", "mktemp", "mkdir", "chmod", "mv", "rm"} {
					path, err := exec.LookPath(tool)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(path, filepath.Join(tools, tool)); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(tools, program), []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}

				cmd := exec.CommandContext(t.Context(), filepath.Join(tools, "sh"), filepath.Join(filepath.Dir(source), "install.sh"))
				cmd.Env = append(os.Environ(), "PATH="+tools, "WALLFACER_VERSION="+test.version,
					"WALLFACER_INSTALL_DIR="+filepath.Join(dir, "bin"), "INSTALL_TEST_PAGE="+test.page)
				out, err := cmd.CombinedOutput()
				installed, _ := os.ReadFile(filepath.Join(dir, "bin", "wallfacer"))
				if test.want == "" {
					if err == nil || len(installed) != 0 || strings.Contains(string(out), "Installed wallfacer") {
						t.Fatalf("installed %q without a release: %v\n%s", installed, err, out)
					}
					return
				}
				if err != nil || string(installed) != "fake binary" {
					t.Fatalf("installed %q: %v\n%s", installed, err, out)
				}
				for _, want := range []string{releases + "/download/" + test.want + "/wallfacer-" + runtime.GOOS + "-", "wallfacer run"} {
					if !strings.Contains(string(out), want) {
						t.Errorf("the output has no %q:\n%s", want, out)
					}
				}
			})
		}
	}
}
