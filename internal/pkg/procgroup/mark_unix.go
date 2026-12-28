// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build linux || darwin

package procgroup

import (
	"errors"
	"fmt"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// process is what the system says about one.
type process struct {
	pid, session int // no session when it has ended
	started      uint64
	ended        bool // and nobody has waited for it yet
}

// MarkOf returns the mark of this process, or of one that it has started with [Start] and
// not waited for yet. Where the system has no such marks, it fails with
// [errors.ErrUnsupported].
func MarkOf(pid int) (Mark, error) {
	p, inProcess := processOf(pid)
	boot, inBoot := bootID()
	session, inSession := unix.Getsid(0) // a group is started in the session of who starts it
	if err := errors.Join(inProcess, inBoot, inSession); err != nil {
		return Mark{}, fmt.Errorf("look at process %d: %w", pid, err)
	}
	return Mark{PID: pid, Session: session, Started: p.started, Boot: boot}, nil
}

// Runs reports whether the process still runs.
func (m Mark) Runs() bool {
	p, err := processOf(m.PID)
	boot, inBoot := bootID()
	return err == nil && inBoot == nil && !p.ended && p.started == m.Started && boot == m.Boot
}

// EndGroup ends what is left of the group that the process was started as. It asks first
// and forces what still runs after farewell. A group that got the same id later is left
// alone.
func (m Mark) EndGroup(farewell time.Duration) error {
	if runs, err := m.groupRuns(); err != nil || !runs {
		return err
	}
	_ = syscall.Kill(-m.PID, syscall.SIGTERM) // what cannot be asked is forced below
	runs, err := m.waitForGroup(farewell, func() {})
	if err != nil || !runs {
		return err
	}
	// Outside of Linux a process that is being started at that moment is in the group a
	// little later, and gets the next one.
	runs, err = m.waitForGroup(patience, func() { _ = syscall.Kill(-m.PID, syscall.SIGKILL) }) // whether it helped is asked
	if err == nil && runs {
		err = fmt.Errorf("group %d has not ended", m.PID)
	}
	return err
}

const (
	// patience is how long a group may take to end when it is forced. A process that waits
	// for a device can take for ever.
	patience = 5 * time.Second
	interval = 10 * time.Millisecond
)

// waitForGroup waits until the group has ended, and reports whether it still runs then.
func (m Mark) waitForGroup(atMost time.Duration, before func()) (runs bool, err error) {
	for end := time.Now().Add(atMost); ; time.Sleep(interval) {
		before()
		if runs, err = m.groupRuns(); err != nil || !runs || time.Now().After(end) {
			return runs, err
		}
	}
}

// groupRuns reports whether something of the group still runs.
//
// The system gives an id to nobody as long as a group has it, so while something is left,
// a process with the id of the group is the first one of it. When that one has ended, the
// session tells the group from one that somebody has started in another terminal.
func (m Mark) groupRuns() (bool, error) {
	// To signal group 0 or 1 is to signal this group or every process.
	if m.PID <= 1 || m.PID == syscall.Getpgrp() || errors.Is(syscall.Kill(-m.PID, 0), syscall.ESRCH) {
		return false, nil
	}
	boot, err := bootID()
	if err != nil || boot != m.Boot {
		return false, err
	}
	members, err := membersOf(m.PID)
	if err != nil {
		return false, fmt.Errorf("look at group %d: %w", m.PID, err)
	}
	runs := false
	for _, p := range members {
		if p.pid == m.PID && p.started != m.Started || !p.ended && p.session != m.Session {
			return false, nil
		}
		runs = runs || !p.ended
	}
	return runs, nil
}
