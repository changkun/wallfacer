// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package procgroup

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// group is a job object. What a process of a job starts belongs to the job too, also
// after the one that started it has ended.
type group struct{ job windows.Handle }

// start lets the command begin only when it is in the job, so that nothing it starts
// can be outside.
func (g *group) start(cmd *exec.Cmd) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("create a job for %s: %w", cmd.Path, err)
	}
	g.job = job
	// Its processes go on without the handle, as a group does elsewhere.
	runtime.AddCleanup(g, func(job windows.Handle) { _ = windows.CloseHandle(job) }, job)

	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	if err := cmd.Start(); err != nil {
		return err
	}
	pid := uint32(cmd.Process.Pid)
	err = assign(job, pid)
	if err == nil {
		err = resume(pid)
	}
	if err != nil {
		_ = cmd.Process.Kill() // it may have ended with its context
		_ = cmd.Wait()         // the reason is err
		return fmt.Errorf("start %s in a job: %w", cmd.Path, err)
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

func (*group) signal(cmd *exec.Cmd, sig os.Signal) error { return cmd.Process.Signal(sig) }

func (g *group) kill(cmd *exec.Cmd) error {
	defer runtime.KeepAlive(g)
	err := windows.TerminateJobObject(g.job, 1)
	// The context can end before the command is in the job.
	if ended := cmd.Process.Kill(); err != nil && !errors.Is(ended, os.ErrProcessDone) {
		return ended
	}
	if err == nil {
		g.waitUntilEmpty()
	}
	return nil
}

// patience is how long a process may take to end. One that waits for a device can take
// for ever.
const patience = 5 * time.Second

// waitUntilEmpty waits for the processes of the job, which end after the call that ends
// them has returned. Until then they have their folder open, and it cannot be deleted.
func (g *group) waitUntilEmpty() {
	for deadline := time.Now().Add(patience); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		var now accounting
		if err := windows.QueryInformationJobObject(g.job, windows.JobObjectBasicAccountingInformation,
			uintptr(unsafe.Pointer(&now)), uint32(unsafe.Sizeof(now)), nil); err != nil || now.activeProcesses == 0 {
			return
		}
	}
}

// accounting is JOBOBJECT_BASIC_ACCOUNTING_INFORMATION, which the package windows lacks.
type accounting struct {
	totalUserTime, totalKernelTime, thisPeriodTotalUserTime, thisPeriodTotalKernelTime int64
	totalPageFaultCount, totalProcesses, activeProcesses, totalTerminatedProcesses     uint32
}
