// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package procgroup

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// system is a job object. What a process of a job starts belongs to the job too, also
// after the one that started it has ended.
type system struct{ job windows.Handle }

// start lets the command begin only when it is in the job, so that nothing it starts
// can be outside.
func (g *Group) start() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("create a job for %s: %w", g.cmd.Path, err)
	}
	g.job = job
	// Its processes go on without the handle, as a group does elsewhere.
	runtime.AddCleanup(g, func(job windows.Handle) { _ = windows.CloseHandle(job) }, job)

	if g.cmd.SysProcAttr == nil {
		g.cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	g.cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	if err := g.cmd.Start(); err != nil {
		return err
	}
	pid := uint32(g.cmd.Process.Pid)
	err = assign(job, pid)
	if err == nil {
		err = resume(pid)
	}
	if err != nil {
		_ = g.cmd.Process.Kill() // it may have ended with its context
		_ = g.cmd.Wait()         // the reason is err
		return fmt.Errorf("start %s in a job: %w", g.cmd.Path, err)
	}
	return nil
}

func assign(job windows.Handle, pid uint32) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(process) }()
	return windows.AssignProcessToJobObject(job, process)
}

// resume starts a process that was created suspended. It has one thread, and os/exec
// keeps no handle of it.
func resume(pid uint32) error {
	threads, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(threads) }()
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	for err = windows.Thread32First(threads, &entry); err == nil; err = windows.Thread32Next(threads, &entry) {
		if entry.OwnerProcessID != pid {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		defer func() { _ = windows.CloseHandle(thread) }()
		_, err = windows.ResumeThread(thread)
		return err
	}
	return errors.New("its thread was not found")
}

func (g *Group) signal(sig os.Signal) error { return g.cmd.Process.Signal(sig) }

func (g *Group) kill() error {
	err := windows.TerminateJobObject(g.job, 1)
	runtime.KeepAlive(g)
	// The context can end before the command is in the job.
	if ended := g.cmd.Process.Kill(); err != nil && !errors.Is(ended, os.ErrProcessDone) {
		return ended
	}
	return nil
}
