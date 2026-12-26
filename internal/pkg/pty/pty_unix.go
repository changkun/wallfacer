// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package pty

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

// system is the side of the terminal that this program holds, and the program on the
// other side. That one leads a session, whose group has its process id.
type system struct {
	master *os.File
	cmd    *exec.Cmd
}

func (t *Terminal) start(dir string, size Size, path string, args []string) error {
	master, slave, err := Open()
	if err != nil {
		return err
	}
	defer func() { _ = slave.Close() }()

	cmd := &exec.Cmd{
		Path: path, Args: append([]string{path}, args...), Dir: dir,
		Stdin: slave, Stdout: slave, Stderr: slave,
		// Ctty is a file of the program: its input.
		SysProcAttr: &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0},
	}
	err = resize(master, size)
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		_ = master.Close()
		return err
	}
	t.system = system{master: master, cmd: cmd}
	return nil
}

func (t *Terminal) follow() {
	_ = t.cmd.Wait() // the exit code says the same
	t.code = t.cmd.ProcessState.ExitCode()
	close(t.done)
}

func (t *Terminal) Read(b []byte) (int, error) {
	n, err := t.master.Read(b)
	if errors.Is(err, syscall.EIO) { // Linux, when no program has the terminal open
		err = io.EOF
	}
	return n, err
}

func (t *Terminal) Write(b []byte) (int, error) { return t.master.Write(b) }

// Resize tells the program that its window has another size.
func (t *Terminal) Resize(size Size) error { return resize(t.master, size) }

func resize(master *os.File, size Size) error {
	// struct winsize, with the size in pixels at the end.
	window := [4]uint16{size.Rows, size.Cols}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(),
		ioctlTIOCSWINSZ, uintptr(unsafe.Pointer(&window)))
	if errno != 0 {
		return errno
	}
	return nil
}

func (t *Terminal) hangUp() { _ = syscall.Kill(-t.cmd.Process.Pid, syscall.SIGHUP) }

func (t *Terminal) kill() { _ = syscall.Kill(-t.cmd.Process.Pid, syscall.SIGKILL) }

func (t *Terminal) release() { _ = t.master.Close() }

func shells() []string { return []string{"/bin/bash", "/bin/sh"} }

// WindowsBuild is 0, because this is not Windows.
func WindowsBuild() uint32 { return 0 }
