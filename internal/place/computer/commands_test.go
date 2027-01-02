// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func never(t *testing.T) func() { return func() { t.Error("a program starts") } }

// The file is one of the folder of the person, which a copy of it does not have.
func TestServe_WhatAProgramIsGiven(t *testing.T) {
	t.Setenv("WALLFACER_SERVER_API_KEY", "ours")
	t.Setenv("OF_THE_PERSON", "theirs")
	folder, copied := t.TempDir(), testrepo.New(t, "web/a.txt", "a\n")
	write(t, folder, "web/env/local", "FROM_FILE=file\nPORT=3000\n")
	line := testrepo.Command(t, copied, `echo "$FROM_FILE,$PORT,$OF_THE_PERSON,[$WALLFACER_SERVER_API_KEY]"`) + " && git rev-parse --show-prefix"
	for name, variables := range map[string]string{
		"where the program runs": "env/local",
		"anywhere":               filepath.Join(folder, "web", "env", "local"),
	} {
		var out bytes.Buffer
		started := 0
		err := computer.New().Serve(t.Context(), place.Program{
			Line: line, Folder: folder, Copy: copied, Within: "web", Variables: variables, Env: map[string]string{"PORT": "4000"},
		}, func() {
			if started++; out.Len() > 0 {
				t.Error("it prints before it starts")
			}
		}, &out)
		if got := out.String(); err != nil || started != 1 || !strings.Contains(got, "file,4000,theirs,[]\n") || !strings.Contains(got, "\nweb/\n") {
			t.Errorf("with a file that is %s it prints %q (%v), started %d times", name, got, err, started)
		}
	}
}

func TestServe_WhenSomethingIsMissing(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	for says, program := range map[string]place.Program{
		"go to the folder of the program: ": {Copy: folder, Within: "gone"},
		"read the variables: ":              {Folder: folder, Copy: folder, Variables: "gone"},
	} {
		program.Line = "echo it runs"
		err := computer.New().Serve(t.Context(), program, never(t), io.Discard)
		if !errors.Is(err, os.ErrNotExist) || !strings.HasPrefix(err.Error(), says) || !strings.Contains(err.Error(), "gone") {
			t.Errorf("the error is %v, want %q", err, says)
		}
	}
}

// How a command has ended is the same for all of them.
func TestCommands_HowOneEnds(t *testing.T) {
	t.Parallel()
	enough := errors.New("enough")
	for _, c := range []struct {
		script string
		want   place.Exited
	}{
		{"exit 3", place.Exited{Code: 3, Text: "exit status 3"}},
		{"exit 0", place.Exited{}},
	} {
		repo := testrepo.New(t, "a.txt", "a\n")
		line := testrepo.Command(t, repo, c.script)
		_, checked := computer.New().Check(t.Context(), hooks.Hook{Run: line}, hooks.Work{Copy: repo}, io.Discard)
		_, printed := computer.New().Print(t.Context(), repo, line, place.Most{})
		served := computer.New().Serve(t.Context(), place.Program{Line: line, Copy: repo}, func() {}, io.Discard)
		for what, err := range map[string]error{"a hook": checked, "one that prints": printed, "a program": served} {
			if c.want.Text == "" {
				if err != nil {
					t.Errorf("%s: %s fails with %v", c.script, what, err)
				}
				continue
			}
			if exit, ok := errors.AsType[*place.Exited](err); !ok || *exit != c.want || err.Error() != c.want.Text {
				t.Errorf("%s: %s ends with %#v, want %+v", c.script, what, err, c.want)
			}
		}
	}
	ended, end := context.WithCancelCause(t.Context())
	end(enough)
	if err := computer.New().Serve(ended, place.Program{Line: "exit 3", Copy: t.TempDir()}, func() {}, io.Discard); !errors.Is(err, enough) {
		t.Errorf("a program that was stopped ends with %v", err)
	}
	if _, err := computer.New().Print(ended, t.TempDir(), "exit 3", place.Most{}); !errors.Is(err, enough) {
		t.Errorf("a command that was stopped ends with %v", err)
	}
}

// What a command leaves behind can hold its output open for ever. The command has ended well, and its
// output is not waited for.
func TestCommands_ThatLeaveSomethingBehind(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the line is written for sh")
	}
	const line = "echo done; sleep 300 &"
	dir := t.TempDir()
	for name, run := range map[string]func(t *testing.T) (out string, err error){
		"a hook": func(t *testing.T) (string, error) {
			var out hooks.Output
			how, err := computer.New().Check(t.Context(), hooks.Hook{Run: line}, hooks.Work{Copy: dir}, &out)
			if how != hooks.Impossible {
				t.Errorf("it has %s", how)
			}
			return out.String(), err
		},
		"a program": func(t *testing.T) (string, error) {
			var out bytes.Buffer
			err := computer.New().Serve(t.Context(), place.Program{Line: line, Copy: dir}, func() {}, &out)
			return out.String(), err
		},
		"one that prints": func(t *testing.T) (string, error) {
			printed, err := computer.New().Print(t.Context(), dir, line, place.Most{Out: 100})
			return string(printed.Out), err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out, err := run(t)
			if exit, ok := errors.AsType[*place.Exited](err); !ok || exit.Code != 0 || exit.Text == "" || strings.TrimSpace(out) != "done" {
				t.Errorf("it prints %q and ends with %#v", out, err)
			}
		})
	}
}

// A server closes what it has open when it is asked to end.
func TestServe_AsksTheProgramToEnd(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot ask a program to end")
	}
	enough := errors.New("enough")
	ctx, end := context.WithCancelCause(t.Context())
	out, dir, ended := livelog.New(), t.TempDir(), make(chan error, 1)
	go func() {
		ended <- computer.New().Serve(ctx, place.Program{Line: `trap 'echo farewell; exit 0' TERM; echo ready; while :; do sleep 0.05; done`, Copy: dir}, func() {}, out)
	}()
	reader := out.NewReader()
	if first, err := reader.ReadChunk(t.Context()); err != nil || string(first) != "ready\n" {
		t.Fatalf("it prints %q (%v)", first, err)
	}
	end(enough)
	if err := <-ended; !errors.Is(err, enough) {
		t.Errorf("it ends with %v", err)
	}
	if last, err := reader.ReadChunk(t.Context()); err != nil || !strings.HasSuffix(string(last), "farewell\n") {
		t.Errorf("at the end it prints %q (%v)", last, err)
	}
}

func TestPrint(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, "a.txt", "a\n")
	line := testrepo.Command(t, repo, "printf 0123456789; printf 'no such host' >&2; exit 3")
	for most, want := range map[place.Most]place.Printed{
		{Out: 10, Said: 12}: {Out: []byte("0123456789"), Said: []byte("no such host")},
		{Out: 4, Said: 7}:   {Out: []byte("0123"), Said: []byte("no such"), Cut: true},
	} {
		got, err := computer.New().Print(t.Context(), repo, line, most)
		if exit, ok := errors.AsType[*place.Exited](err); !ok || exit.Code != 3 || !bytes.Equal(got.Out, want.Out) || !bytes.Equal(got.Said, want.Said) || got.Cut != want.Cut {
			t.Errorf("with %+v it prints %q and %q, cut %t (%v)", most, got.Out, got.Said, got.Cut, err)
		}
	}
	_, err := computer.New().Print(t.Context(), filepath.Join(repo, "gone"), "echo it runs", place.Most{Out: 100})
	if _, ran := errors.AsType[*place.Exited](err); err == nil || ran {
		t.Errorf("in a folder that is not there it ends with %v", err)
	}
	late, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := computer.New().Print(late, repo, testrepo.Command(t, repo, "sleep 300"), place.Most{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("after its time it ends with %v", err)
	}
}

func TestFreePorts(t *testing.T) {
	t.Parallel()
	var taken net.ListenConfig
	l, err := taken.Listen(t.Context(), "tcp", "127.0.0.1:0")
	must(t, err)
	defer func() { must(t, l.Close()) }()
	_, port, err := net.SplitHostPort(l.Addr().String())
	must(t, err)
	used, err := strconv.Atoi(port)
	must(t, err)

	free := computer.New().FreePorts(t.Context(), []int{used, 0, 0})
	if all := append(slices.Clone(free), used, 0); len(free) != 3 || len(slices.Compact(slices.Sorted(slices.Values(all)))) != 5 {
		t.Errorf("the ports are %d, and %d is in use", free, used)
	}
	// A process that another test starts at this moment has them open until it runs.
	testwait.Until(t, func() bool { return slices.Equal(computer.New().FreePorts(t.Context(), free), free) }, "the free ports are given again")
}
