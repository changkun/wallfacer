// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shell_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/pkg/shell"
)

func TestRunUsesTheFolderAndReturnsTheOutput(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "here.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	list := "ls"
	if runtime.GOOS == "windows" {
		list = "dir /b"
	}
	out, err := shell.Run(t.Context(), dir, list+" && echo done")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(out); len(got) != 2 || got[0] != "here.txt" || got[1] != "done" {
		t.Errorf("output = %q", out)
	}
}

// Quotes group words, and are not part of them.
func TestRunKeepsWhatIsQuotedTogether(t *testing.T) {
	for line, want := range map[string]string{
		`git -c user.name="A B" config user.name`:        "A B",
		`"git" -c user.name="A B" config user.name`:      "A B",
		`git -c user.name="A B" config "user.name"`:      "A B",
		`"git" -c user.name="A && B" config "user.name"`: "A && B",
	} {
		if out, err := shell.Run(t.Context(), t.TempDir(), line); err != nil || out != want {
			t.Errorf("%s: %q, %v, want %q", line, out, err, want)
		}
	}
}

func TestRunKeepsTheOutputOfAFailure(t *testing.T) {
	out, err := shell.Run(t.Context(), t.TempDir(), "echo wrong 1>&2 && exit 3")
	if err == nil {
		t.Error("a command that ended with 3 succeeded")
	}
	if out != "wrong" {
		t.Errorf("output = %q", out)
	}
}

func TestRunKeepsTheEndOfALongOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the line is written for sh")
	}
	out, err := shell.Run(t.Context(), t.TempDir(), `echo first; i=0; while [ $i -lt 30000 ]; do echo "日本語"; i=$((i+1)); done; echo last`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > shell.OutputLimit || !strings.HasSuffix(out, "last") || strings.Contains(out, "first") {
		t.Errorf("kept %d bytes that end with %q", len(out), out[max(0, len(out)-20):])
	}
	if strings.ContainsRune(out, '�') {
		t.Error("the output begins in the middle of a character")
	}
}

func TestRunStopsWhatTheCommandStarted(t *testing.T) {
	line := "sleep 300 & sleep 300"
	if runtime.GOOS == "windows" {
		line = "start /b ping -n 300 127.0.0.1 & ping -n 300 127.0.0.1"
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	begin := time.Now()
	// The child holds the output open, so Run ends early only if it is stopped too.
	_, err := shell.Run(ctx, t.TempDir(), line)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
	if took := time.Since(begin); took > 4*time.Second {
		t.Errorf("took %v", took)
	}
}

// The settings of Wallfacer have keys, which a command of a project has no business with.
func TestACommandGetsNoSettingsOfWallfacer(t *testing.T) {
	t.Setenv("WALLFACER_SERVER_API_KEY", "ours")
	t.Setenv("OF_THE_PERSON", "theirs")
	show := `echo "[$WALLFACER_SERVER_API_KEY] $OF_THE_PERSON"`
	if runtime.GOOS == "windows" {
		show = "set WALLFACER_ & set OF_THE_PERSON"
	}
	out, err := shell.Run(t.Context(), t.TempDir(), show)
	if err != nil || strings.Contains(out, "ours") || !strings.Contains(out, "theirs") {
		t.Errorf("Run gives a command %q (%v)", out, err)
	}
	var printed, said bytes.Buffer
	err = shell.Print(t.Context(), t.TempDir(), show, &printed, &said)
	if out := printed.String() + said.String(); err != nil || strings.Contains(out, "ours") || !strings.Contains(out, "theirs") {
		t.Errorf("Print gives a command %q (%v)", out, err)
	}
}

func TestServePassesOnWhatIsPrintedAndSetsTheVariables(t *testing.T) {
	line := `echo "$GREETING"; exit 3`
	if runtime.GOOS == "windows" {
		line = "echo %GREETING%& exit 3"
	}
	var out bytes.Buffer
	err := shell.Serve(t.Context(), t.TempDir(), line, append(os.Environ(), "GREETING=hello"), &out)
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 3 {
		t.Errorf("err = %v, want an end with 3", err)
	}
	if got := strings.TrimSpace(out.String()); got != "hello" {
		t.Errorf("printed %q", got)
	}
}

func TestServeSaysWhyNothingRuns(t *testing.T) {
	var out bytes.Buffer
	if err := shell.Serve(t.Context(), filepath.Join(t.TempDir(), "gone"), "echo hello", os.Environ(), &out); err == nil {
		t.Error("a command runs in a folder that is not there")
	}
	why := errors.New("the server stops")
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(why)
	if err := shell.Serve(ctx, t.TempDir(), "echo hello", os.Environ(), &out); !errors.Is(err, why) {
		t.Errorf("after the end: %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("printed %q", out.String())
	}
}

// A server closes what it has open when it is asked to end.
func TestServeAsksTheCommandToEnd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot ask a program to end")
	}
	ctx, cancel := context.WithCancel(t.Context())
	out := livelog.New()
	ended := make(chan error, 1)
	go func() {
		ended <- shell.Serve(ctx, t.TempDir(), `trap 'echo farewell; exit 0' TERM; echo ready; while :; do sleep 0.05; done`, os.Environ(), out)
	}()
	reader := out.NewReader()
	if first, err := reader.ReadChunk(t.Context()); err != nil || string(first) != "ready\n" {
		t.Fatalf("read %q, %v", first, err)
	}
	cancel()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	// The shell may say that its sleep was stopped.
	if last, err := reader.ReadChunk(t.Context()); err != nil || !strings.HasSuffix(string(last), "farewell\n") {
		t.Errorf("read %q, %v", last, err)
	}
}

// The program behind an npm script goes on when only the shell before it ends.
func TestServeLeavesNothingRunning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the line is written for sh")
	}
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	// A file is given to the command itself, so whoever is left keeps it open.
	err = shell.Serve(t.Context(), t.TempDir(), `(trap '' TERM; sleep 300) & exit 0`, os.Environ(), write)
	_ = write.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := read.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(read); err != nil {
		t.Errorf("what the command started is still running: %v", err)
	}
}

func TestEnvironmentLeavesNoCaches(t *testing.T) {
	const variable = "PYTHONDONTWRITEBYTECODE"
	t.Setenv(variable, "0")
	if env := shell.Environment(); !slices.Contains(env, variable+"=0") || slices.Contains(env, variable+"=1") {
		t.Error("what the person has set is not kept")
	}
	if err := os.Unsetenv(variable); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(shell.Environment(), variable+"=1") {
		t.Error("Python would leave its compiled files in the repository")
	}
}
