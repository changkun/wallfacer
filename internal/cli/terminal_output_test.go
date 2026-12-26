// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package cli

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/ansi"
	"latere.ai/x/wallfacer/internal/pkg/pty"
)

// oneTaskServer answers with a board of one task that is done.
func oneTaskServer(t *testing.T) string {
	t.Helper()
	return serveWorkspaces(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"11111111-1111-1111-1111-111111111111","title":"A","status":"done"}]`))
	}).URL
}

// onTerminal returns what fn prints when the standard output is a terminal.
func onTerminal(t *testing.T, fn func()) string {
	t.Helper()
	terminal, stdout, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = terminal.Close() }()
	defer func() { _ = stdout.Close() }()
	old := os.Stdout
	os.Stdout = stdout
	fn()
	os.Stdout = old

	// Closing the terminal can drop what was not read yet, so a last line
	// marks the end.
	const end = "END OF OUTPUT"
	if _, err := fmt.Fprintln(stdout, end); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for lines := bufio.NewScanner(terminal); lines.Scan(); {
		if lines.Text() == end {
			return out.String()
		}
		out.WriteString(lines.Text() + "\n")
	}
	t.Fatalf("the terminal closed after %q", out.String())
	return ""
}

func TestCommand_ColoursATerminalOnly(t *testing.T) {
	addr := oneTaskServer(t)
	stageSpecs(t, map[string]string{"specs/local/warned.md": warnedSpec("Warned")})
	runs := map[string]struct {
		run  func()
		want string
	}{
		"status":        {func() { RunStatus("", []string{"-addr", addr}) }, ansi.Bold + ansi.Green + "Done" + ansi.Reset},
		"spec validate": {func() { RunSpec("", []string{"validate"}) }, ansi.Yellow + "warning" + ansi.Reset},
		"spec new":      {func() { RunSpec("", []string{"new", "-force", "specs/local/new.md"}) }, ansi.Green + "✓" + ansi.Reset},
	}
	for name, tt := range runs {
		t.Run(name, func(t *testing.T) {
			t.Setenv("TERM", "xterm-256color")
			t.Setenv("NO_COLOR", "")
			if out := onTerminal(t, tt.run); !strings.Contains(out, tt.want) {
				t.Errorf("in a terminal: %q, want %q in it", out, tt.want)
			}
			if out := captureStdout(tt.run); strings.Contains(out, "\x1b") {
				t.Errorf("in a pipe: %q, want no escape codes", out)
			}
			t.Setenv("NO_COLOR", "1")
			if out := onTerminal(t, tt.run); strings.Contains(out, "\x1b") {
				t.Errorf("with NO_COLOR: %q, want no escape codes", out)
			}
		})
	}
}

// NO_COLOR says nothing about the screen, which status -watch still clears.
func TestCommand_StatusWatchClearsATerminalOnly(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	watch := []string{"-test.run=^TestCommand_ExitHelper$", "-test.count=1"}
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "1")
	t.Setenv(exitArgsVar, "status\n-watch\n-addr\n"+oneTaskServer(t))
	// screen reads up to the last line of the first board.
	screen := func(f io.Reader) string {
		var out strings.Builder
		for lines := bufio.NewScanner(f); lines.Scan(); {
			out.WriteString(lines.Text() + "\n")
			if strings.HasPrefix(lines.Text(), "Total:") {
				return out.String()
			}
		}
		t.Fatalf("no board in %q", out.String())
		return ""
	}

	terminal, err := pty.Start(t.TempDir(), pty.Size{Cols: 80, Rows: 24}, exe, watch...)
	if err != nil {
		t.Fatal(err)
	}
	defer terminal.Close()
	if out := screen(terminal); !strings.HasPrefix(out, ansi.ClearScreen+"Wallfacer") {
		t.Errorf("in a terminal: %q, want the screen cleared first and no colour", out)
	}

	inPipe := exec.CommandContext(t.Context(), exe, watch...)
	inPipe.Dir = t.TempDir()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	inPipe.Stdout = w
	if err := inPipe.Start(); err != nil {
		t.Fatal(err)
	}
	_ = w.Close() // the child has its own
	defer func() {
		_ = inPipe.Process.Kill() // it only ends by a signal
		_ = inPipe.Wait()
	}()
	if out := screen(r); strings.Contains(out, "\x1b") {
		t.Errorf("in a pipe: %q, want no escape codes", out)
	}
}
