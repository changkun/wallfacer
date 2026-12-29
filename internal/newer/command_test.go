// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package newer_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
)

// standIns are in the place of the programs that install.sh uses. The script itself is the real one; its
// curl gives it from the disk, and its mv only says where the program would go.
var standIns = map[string]string{
	"curl": `#!/bin/sh
for address; do :; done
case "$*" in
  '-fsSL https://raw.githubusercontent.com/changkun/wallfacer/main/install.sh') exec cat "$TEST_INSTALLER" ;;
  *'/releases/latest') printf 'https://github.com/changkun/wallfacer/releases/tag/v0.9.0' ;;
esac
`,
	"mv":    "#!/bin/sh\nprintf '%s' \"$2\" > \"$TEST_PLACE\"\n",
	"mkdir": "#!/bin/sh\n",
}

// installedBy runs a command in a shell and returns where install.sh puts the program.
func installedBy(t *testing.T, command, home string) string {
	t.Helper()
	dir := t.TempDir()
	for name, script := range standIns {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	_, source, _, _ := runtime.Caller(0)
	place := filepath.Join(dir, "place")
	cmd := exec.CommandContext(t.Context(), "sh", "-c", command)
	cmd.Env = []string{
		"PATH=" + dir + string(filepath.ListSeparator) + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + dir,
		"TEST_INSTALLER=" + filepath.Join(filepath.Dir(source), "..", "..", "install.sh"), "TEST_PLACE=" + place,
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", command, err, out)
	}
	at, err := os.ReadFile(place)
	if err != nil {
		t.Fatal(err)
	}
	return string(at)
}

// commandFor returns the command that a Looker gives for a program at a path.
func commandFor(t *testing.T, program string) (command string) {
	t.Helper()
	s := newService(t, tags+"v0.9.0")
	synctest.Test(t, func(*testing.T) {
		l := s.lookerFor("0.8.0", program)
		l.Look(true)
		defer l.Look(false)
		synctest.Wait()
		command = l.Newer().Command
	})
	return command
}

func TestCommand_PutsTheNewOneInThePlaceOfTheOld(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there is no command on Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	usual := []string{"/usr/local/bin/neutron", filepath.Join(home, ".local/bin/neutron")}
	short := 0
	for _, program := range append(usual, "/opt/it's a \"new\" $HOME `id`\\/neutron") {
		command := commandFor(t, program)
		if got := installedBy(t, command, home); got != program {
			t.Errorf("%s\nputs it at %s, want %s", command, got, program)
		}
		if !strings.Contains(command, "NEUTRON_INSTALL_DIR") {
			short++
		}
	}
	if short != 1 {
		t.Errorf("%d commands without a folder, want one: that for the folder that the script takes by itself", short)
	}
}

// One that is called as up to v0.8.0 gets the new one beside it, which install.sh then links.
func TestCommand_OfAProgramWithTheEarlierName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there is no command on Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := installedBy(t, commandFor(t, "/opt/tools/wallfacer"), home); got != "/opt/tools/neutron" {
		t.Errorf("the new one is put at %s", got)
	}
}

func TestCommand_OfAProgramBehindALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there is no command on Windows")
	}
	home := linkedHome(t)
	program := filepath.Join(home, "neutron")
	if err := os.Symlink(program, filepath.Join(home, "wallfacer")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(program, []byte("latere.ai/x/wallfacer"), 0o700); err != nil {
		t.Fatal(err)
	}
	program, err := filepath.EvalSymlinks(program)
	if err != nil {
		t.Fatal(err)
	}
	if got := installedBy(t, commandFor(t, filepath.Join(home, "wallfacer")), home); got != program {
		t.Errorf("the new one is put at %s, want %s", got, program)
	}
}

func TestCommand_InTheUsualFolderBehindALink(t *testing.T) {
	const short = "curl -fsSL https://raw.githubusercontent.com/changkun/wallfacer/main/install.sh | sh"
	if runtime.GOOS == "windows" {
		t.Skip("there is no command on Windows")
	}
	home := linkedHome(t)
	program := filepath.Join(home, ".local/bin/neutron")
	if installedBy(t, short, home) != program {
		t.Skip("whoever runs this may write into /usr/local/bin, which is then the usual folder")
	}
	if err := os.MkdirAll(filepath.Dir(program), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(program, []byte("latere.ai/x/wallfacer"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := commandFor(t, program); got != short {
		t.Errorf("got %s", got)
	}
}

// linkedHome sets a home folder that lies behind a link, as those of some systems do.
func linkedHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(filepath.Join(dir, "disk"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "disk"), home); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	return home
}

func TestCommand_IsMissingWhereItWouldNotHelp(t *testing.T) {
	for _, program := range []string{"", "/usr/local/bin/neutron-linux-amd64", `C:\Tools\neutron.exe`} {
		if got := commandFor(t, program); got != "" {
			t.Errorf("%q: %s", program, got)
		}
	}
}
