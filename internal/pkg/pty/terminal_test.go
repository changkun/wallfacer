// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package pty_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/pkg/pty"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// The tests start their own program, which behaves the same on every system.
const (
	talks  = "a-program-that-talks"
	starts = "a-program-that-starts-another"
	stays  = "a-program-that-stays"
)

func TestMain(m *testing.M) {
	if len(os.Args) < 2 {
		os.Exit(m.Run())
	}
	switch os.Args[1] {
	case talks:
		talk()
	case starts:
		if err := exec.CommandContext(context.Background(), os.Args[0], stays, os.Args[2]).Start(); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		stay(os.Args[2])
	case stays:
		stay(os.Args[2])
	default:
		os.Exit(m.Run())
	}
}

// talk answers what is typed.
func talk() {
	fmt.Println("begun")
	lines := bufio.NewScanner(os.Stdin)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if size, asked := strings.CutPrefix(line, "size "); asked {
			awaitSize(size)
			continue
		}
		switch line {
		case "folder":
			dir, err := os.Getwd()
			fmt.Println("folder", filepath.Base(dir), err)
		case "end":
			fmt.Println("last words")
			os.Exit(7)
		default:
			fmt.Println("heard", strings.ToUpper(line))
		}
	}
}

// awaitSize waits for the window to have the size, because a console learns of a new one
// and of what is typed in no particular order.
func awaitSize(want string) {
	var got string
	for end := time.Now().Add(testwait.Limit / 2); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		cols, rows, err := windowSize()
		if got = fmt.Sprintf("%dx%d", cols, rows); err != nil {
			got = err.Error()
		}
		if got == want {
			break
		}
	}
	fmt.Println("the window is", got)
}

// stay holds a connection to address for as long as the program runs.
func stay(address string) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(context.Background(), "tcp", address)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	_, _ = conn.Read(make([]byte, 1))
}

// A screen has what a terminal wrote.
type screen struct {
	mu    sync.Mutex
	text  strings.Builder
	ended chan struct{}
	err   error
}

// start starts the program of the tests with a role, and reads what it prints.
func start(t *testing.T, args ...string) (*pty.Terminal, *screen) {
	t.Helper()
	term, err := pty.Start(t.TempDir(), pty.Size{Cols: 91, Rows: 27}, os.Args[0], args...)
	if err != nil {
		t.Fatal(err)
	}
	s := &screen{ended: make(chan struct{})}
	go func() {
		defer close(s.ended)
		buf := make([]byte, 1024)
		for {
			n, err := term.Read(buf)
			s.mu.Lock()
			s.text.Write(buf[:n])
			s.err = err
			s.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		term.Close()
		testwait.Closed(t, term.Done()) // it uses its folder until then
		testwait.Closed(t, s.ended)
	})
	return term, s
}

func (s *screen) shows(t *testing.T, want string) {
	t.Helper()
	defer func() {
		if t.Failed() {
			s.mu.Lock()
			t.Logf("the terminal wrote %q", s.text.String())
			s.mu.Unlock()
		}
	}()
	waittest.For(t, testwait.Limit, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return strings.Contains(s.text.String(), want)
	})
}

func typeLine(t *testing.T, term *pty.Terminal, line string) {
	t.Helper()
	if _, err := io.WriteString(term, line+"\r"); err != nil {
		t.Fatal(err)
	}
}

func TestAProgramReadsAndWritesItsTerminal(t *testing.T) {
	term, s := start(t, talks)
	s.shows(t, "begun")
	typeLine(t, term, "good morning")
	s.shows(t, "heard GOOD MORNING")
	typeLine(t, term, "folder")
	s.shows(t, "folder 001")
	if code := term.ExitCode(); code != -1 {
		t.Errorf("exit code %d while the program runs", code)
	}
}

func TestAProgramKnowsTheSizeOfItsWindow(t *testing.T) {
	term, s := start(t, talks)
	s.shows(t, "begun")
	typeLine(t, term, "size 91x27")
	s.shows(t, "the window is 91x27")
	if err := term.Resize(pty.Size{Cols: 133, Rows: 41}); err != nil {
		t.Fatal(err)
	}
	typeLine(t, term, "size 133x41")
	s.shows(t, "the window is 133x41")
}

// What a program prints right before its end is read, and then nothing more.
func TestTheOutputEndsWithTheProgram(t *testing.T) {
	term, s := start(t, talks)
	s.shows(t, "begun")
	typeLine(t, term, "end")
	testwait.Closed(t, term.Done())
	if code := term.ExitCode(); code != 7 {
		t.Errorf("exit code %d, want 7", code)
	}
	testwait.Closed(t, s.ended)
	s.shows(t, "last words")
	if !errors.Is(s.err, io.EOF) {
		t.Errorf("the output ended with %v", s.err)
	}
}

func TestCloseEndsEverythingInTheTerminal(t *testing.T) {
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	ended := make(chan struct{}, 2)
	begun := make(chan struct{}, 2)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			begun <- struct{}{}
			go func() {
				_, _ = io.Copy(io.Discard, conn)
				_ = conn.Close()
				ended <- struct{}{}
			}()
		}
	}()
	term, s := start(t, starts, listener.Addr().String())
	testwait.Closed(t, begun)
	testwait.Closed(t, begun)

	var closing sync.WaitGroup
	for range 3 {
		closing.Go(term.Close)
	}
	closing.Wait()
	testwait.Closed(t, term.Done())
	testwait.Closed(t, ended)
	testwait.Closed(t, ended)
	testwait.Closed(t, s.ended)
	if err := term.Resize(pty.Size{Cols: 80, Rows: 24}); err == nil {
		t.Error("a closed terminal has another size now")
	}
}

func TestAProgramThatDoesNotExist(t *testing.T) {
	term, err := pty.Start(t.TempDir(), pty.Size{Cols: 80, Rows: 24}, filepath.Join(t.TempDir(), "none"))
	if err == nil {
		term.Close()
		t.Fatal("a program that does not exist was started")
	}
}

func TestShell(t *testing.T) {
	t.Setenv("SHELL", os.Args[0])
	if got := pty.Shell(); got != os.Args[0] {
		t.Errorf("shell %s, want the one of the environment", got)
	}
	for _, none := range []string{"", "/no/such/shell"} {
		t.Setenv("SHELL", none)
		if _, err := os.Stat(pty.Shell()); err != nil {
			t.Errorf("SHELL=%q: %v", none, err)
		}
	}
}
