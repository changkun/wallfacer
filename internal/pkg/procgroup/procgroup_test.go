// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package procgroup_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/procgroup"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

const role = "PROCGROUP_TEST_ROLE"

// TestMain lets the tests start their own program, which every system has.
func TestMain(m *testing.M) {
	switch os.Getenv(role) {
	case "":
		os.Exit(m.Run())
	case "waits", "leaves":
		child := startChild()
		if os.Getenv(role) == "waits" {
			_ = child.Wait()
		}
	case "grows":
		for range 50 {
			startChild()
		}
		time.Sleep(5 * time.Minute)
	case "child":
		fmt.Println("started")
		time.Sleep(5 * time.Minute)
	}
}

func startChild() *exec.Cmd {
	child := exec.CommandContext(context.Background(), os.Args[0])
	child.Env = append(os.Environ(), role+"=child")
	child.Stdout = os.Stdout
	if err := child.Start(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	return child
}

// start runs a command that starts another one, and returns when both run. The channel
// is closed when neither has its end of the pipe any more.
func start(t *testing.T, cmd *exec.Cmd, as string) (g *procgroup.Group, ended <-chan struct{}) {
	t.Helper()
	cmd.Env = append(os.Environ(), role+"="+as)
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout = write
	g, err = procgroup.Start(cmd)
	_ = write.Close()
	if err != nil {
		t.Fatal(err)
	}
	out := bufio.NewReader(read)
	if line, err := out.ReadString('\n'); err != nil {
		t.Fatal(line, err)
	}
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		_, _ = io.Copy(io.Discard, out)
		_ = read.Close()
	}()
	return g, closed
}

// A build or a test runner that a command started ends with it.
func TestTheGroupEndsWithTheCommand(t *testing.T) {
	for name, stop := range map[string]func(g *procgroup.Group, cancel func()) error{
		"killed": func(g *procgroup.Group, _ func()) error { return g.Kill() },
		"signaled": func(g *procgroup.Group, _ func()) error {
			err := g.Signal(syscall.SIGTERM)
			if runtime.GOOS == "windows" {
				if err == nil {
					t.Error("a signal was sent on Windows")
				}
				return g.Kill()
			}
			return err
		},
		"the end of its context": func(_ *procgroup.Group, cancel func()) error { cancel(); return nil },
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0])
			g, ended := start(t, cmd, "waits")
			// The context is only looked at by who waits for the command.
			waited := make(chan error, 1)
			go func() { waited <- cmd.Wait() }()
			if err := stop(g, cancel); err != nil {
				t.Fatal(err)
			}
			testwait.Closed(t, ended)
			if err := <-waited; err == nil {
				t.Error("the command ended without an error after it was stopped")
			}
		})
	}
}

func TestWhatACommandLeavesBehindCanBeEnded(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	g, ended := start(t, cmd, "leaves")
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
		t.Fatal("what the command left behind has ended with it")
	default:
	}
	if err := g.Kill(); err != nil {
		t.Fatal(err)
	}
	testwait.Closed(t, ended)
}

// Windows does not delete the folder that a program works in.
func TestTheFolderOfAGroupCanBeDeleted(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Dir = filepath.Join(t.TempDir(), "work")
	if err := os.Mkdir(cmd.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	g, _ := start(t, cmd, "waits")
	if err := g.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(cmd.Dir); err != nil {
		t.Error(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Error("the command ended without an error after it was stopped")
	}
}

// The end can come while the command starts others.
func TestAGroupThatGrowsEnds(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	g, ended := start(t, cmd, "grows")
	if err := g.Kill(); err != nil {
		t.Fatal(err)
	}
	testwait.Closed(t, ended)
	if err := cmd.Wait(); err == nil {
		t.Error("the command ended without an error after it was stopped")
	}
}

func TestACommandThatCannotStart(t *testing.T) {
	if err := procgroup.Run(exec.CommandContext(t.Context(), t.TempDir()+"/none")); err == nil {
		t.Error("a program that does not exist was run")
	}
}
