// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build linux || darwin

package procgroup_test

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/procgroup"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func markOf(t *testing.T, pid int) procgroup.Mark {
	t.Helper()
	m, err := procgroup.MarkOf(pid)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Another program knows a group by its mark only, whether its first process still runs or not.
func TestAGroupIsEndedByItsMark(t *testing.T) {
	for _, as := range []string{"waits", "leaves", "stubborn"} {
		t.Run(as, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), os.Args[0])
			_, ended := start(t, cmd, as)
			mark := markOf(t, cmd.Process.Pid)
			waited := make(chan error, 1)
			go func() { waited <- cmd.Wait() }()
			if as == "leaves" {
				<-waited
			}
			if as != "leaves" && !mark.Runs() {
				t.Error("the first process does not run")
			}
			if err := mark.EndGroup(100 * time.Millisecond); err != nil {
				t.Fatal(err)
			}
			testwait.Closed(t, ended)
			if mark.Runs() {
				t.Error("the first process still runs")
			}
			if err := mark.EndGroup(time.Minute); err != nil {
				t.Errorf("a group that is gone: %v", err)
			}
		})
	}
}

// The system gives the id of a process that has ended to another one.
func TestAnotherGroupWithTheSameIDIsLeftAlone(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	g, _ := start(t, cmd, "waits")
	defer func() {
		_ = g.Kill()
		_ = cmd.Wait()
	}()
	mark := markOf(t, cmd.Process.Pid)
	before, elsewhere, earlier := mark, mark, mark
	before.Started--
	elsewhere.Session++
	earlier.Boot = "another start of the computer"
	for name, m := range map[string]procgroup.Mark{
		"started before": before, "in another session": elsewhere, "before the computer was started": earlier,
		"every process": {PID: 1}, "no process": {},
	} {
		if err := m.EndGroup(0); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if name != "in another session" && m.Runs() {
			t.Errorf("%s: it runs", name)
		}
	}
	if !mark.Runs() {
		t.Error("a process was ended that has only the id of the one before")
	}
	if m, err := procgroup.MarkOf(-1); err == nil {
		t.Errorf("a process that does not exist has the mark %v", m)
	}
	if own := markOf(t, os.Getpid()); !own.Runs() {
		t.Error("this process does not run")
	}
}
