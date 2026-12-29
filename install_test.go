// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package main

import (
	"cmp"
	"maps"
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

const installerReleases = "https://github.com/changkun/wallfacer/releases"

// An installerRun is one of install.sh, with a curl or a wget that asks nobody, and with no
// other program for downloads in reach.
type installerRun struct {
	program string // that downloads
	page    string // where the newest release is
	there   map[string]string
	env     []string
	system  string // as uname names it, empty for the one of this computer
}

// folder returns the folder into which it installs, what is in there afterwards, and what the
// script prints.
func (r installerRun) folder(t *testing.T) (string, map[string]string, string, error) {
	t.Helper()
	dir := t.TempDir()
	tools, into := filepath.Join(dir, "tools"), filepath.Join(dir, "bin")
	write := func(folder string, files map[string]string) {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	write(tools, map[string]string{r.program: map[string]string{"curl": installerCurl, "wget": installerWget}[r.program]})
	if r.system != "" {
		write(tools, map[string]string{"uname": "#!/bin/sh\ncase $1 in -s) echo " + r.system + " ;; *) echo x86_64 ;; esac\n"})
	}
	if r.there != nil {
		write(into, r.there)
	}
	for _, tool := range []string{"sh", "uname", "sed", "tr", "mktemp", "mkdir", "chmod", "mv", "rm", "grep", "ln", "cp"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(tools, tool)); err != nil && !os.IsExist(err) {
			t.Fatal(err)
		}
	}
	_, source, _, _ := runtime.Caller(0)
	cmd := exec.CommandContext(t.Context(), filepath.Join(tools, "sh"), filepath.Join(filepath.Dir(source), "install.sh"))
	cmd.Env = append(append(os.Environ(), "PATH="+tools, "NEUTRON_INSTALL_DIR="+into, "INSTALL_TEST_PAGE="+r.page), r.env...)
	out, err := cmd.CombinedOutput()

	files := map[string]string{}
	entries, _ := os.ReadDir(into) // which is not there when nothing was installed
	for _, e := range entries {
		content, err := os.ReadFile(filepath.Join(into, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = string(content)
	}
	return into, files, string(out), err
}

func TestInstaller(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("installer requires a POSIX shell")
	}
	for _, program := range []string{"curl", "wget"} {
		for name, test := range map[string]struct {
			page, version string // where the newest release is, and the one asked for
			command       string // that is installed, none if it fails
			from          string // the beginning of the address of its file
		}{
			"the newest release":     {page: "/tag/v9.8.7", command: "neutron", from: "/download/v9.8.7/neutron-"},
			"a certain release":      {version: "v1.2.3-beta", command: "neutron", from: "/download/v1.2.3-beta/neutron-"},
			"the first of its name":  {version: "v0.8.1", command: "neutron", from: "/download/v0.8.1/neutron-"},
			"the last with the old":  {page: "/tag/v0.8.0", command: "wallfacer", from: "/download/v0.8.0/wallfacer-"},
			"an old one":             {version: "v0.6.1", command: "wallfacer", from: "/download/v0.6.1/wallfacer-"},
			"GitHub does not answer": {},
			"there is no release":    {page: "/"},
		} {
			t.Run(program+"/"+name, func(t *testing.T) {
				t.Parallel()
				run := installerRun{program: program, env: []string{"NEUTRON_VERSION=" + test.version}}
				if test.page != "" {
					run.page = installerReleases + strings.TrimSuffix(test.page, "/")
				}
				_, files, out, err := run.folder(t)
				if test.command == "" {
					if err == nil || len(files) != 0 || strings.Contains(out, "Installed") {
						t.Fatalf("installed %q without a release: %v\n%s", files, err, out)
					}
					return
				}
				if want := map[string]string{test.command: "fake binary"}; err != nil || !maps.Equal(files, want) {
					t.Fatalf("installed %q, want %q: %v\n%s", files, want, err, out)
				}
				for _, want := range []string{installerReleases + test.from + runtime.GOOS + "-", test.command + " run"} {
					if !strings.Contains(out, want) {
						t.Errorf("the output has no %q:\n%s", want, out)
					}
				}
			})
		}
	}
}

// Whoever has the program under its old name gets the new one under both, and nobody else gets
// a second name. A program of others is not touched.
func TestInstaller_BesideWhatIsThere(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("installer requires a POSIX shell")
	}
	const ours, others, is = "ELF\x00\xff latere.ai/x/wallfacer/internal/cli", "ELF\x00\xff the network of others", "fake binary"
	for name, test := range map[string]struct {
		system, version string
		there, want     map[string]string
		refused         bool
	}{
		"the program with its old name": {there: map[string]string{"wallfacer": ours}, want: map[string]string{"wallfacer": is, "neutron": is}},
		"both":                          {there: map[string]string{"wallfacer": ours, "neutron": ours}, want: map[string]string{"wallfacer": is, "neutron": is}},
		"on Windows": {
			system: "MINGW64_NT-10.0",
			there:  map[string]string{"wallfacer.exe": ours}, want: map[string]string{"wallfacer.exe": is, "neutron.exe": is},
		},
		"a neutron of others":   {there: map[string]string{"neutron": others}, want: map[string]string{"neutron": others}, refused: true},
		"a wallfacer of others": {there: map[string]string{"wallfacer": others}, want: map[string]string{"wallfacer": others, "neutron": is}},
		"the way back":          {version: "v0.8.0", there: map[string]string{"wallfacer": ours, "neutron": ours}, want: map[string]string{"wallfacer": is, "neutron": ours}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := installerRun{program: "curl", there: test.there, system: test.system, env: []string{"NEUTRON_VERSION=" + cmp.Or(test.version, "v9.8.7")}}
			into, files, out, err := run.folder(t)
			if (err != nil) != test.refused || !maps.Equal(files, test.want) {
				t.Fatalf("there is %q, want %q: %v\n%s", files, test.want, err, out)
			}
			if test.refused && !strings.Contains(out, filepath.Join(into, "neutron")+" is another program") {
				t.Errorf("the output does not say why:\n%s", out)
			}
			_, err = os.Readlink(filepath.Join(into, "wallfacer"))
			if linked, want := err == nil, files["wallfacer"] == is && files["neutron"] == is; linked != want {
				t.Errorf("wallfacer is a link: %v, want %v", linked, want)
			}
		})
	}
}

// v0.8.0 and its guide have told people the old names of the variables.
func TestInstaller_TakesTheOldVariables(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("installer requires a POSIX shell")
	}
	other := filepath.Join(t.TempDir(), "other")
	old := []string{"WALLFACER_VERSION=v9.8.7", "WALLFACER_INSTALL_DIR=" + other}
	_, files, out, err := installerRun{program: "curl", env: append(old, "NEUTRON_INSTALL_DIR=", "NEUTRON_VERSION=")}.folder(t)
	if content, _ := os.ReadFile(filepath.Join(other, "neutron")); err != nil || len(files) != 0 || string(content) != "fake binary" {
		t.Errorf("the old variables are not used: %v\n%s", err, out)
	}
	_, files, out, err = installerRun{program: "curl", env: append(old, "NEUTRON_VERSION=v9.8.8")}.folder(t)
	if err != nil || files["neutron"] == "" || !strings.Contains(out, "/v9.8.8/") {
		t.Errorf("the new variables do not count before the old: %v\n%s", err, out)
	}
}
