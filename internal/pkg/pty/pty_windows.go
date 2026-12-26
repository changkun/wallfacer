// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package pty

import (
	"errors"
	"io"
	"math"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// firstBuild is Windows 10 1809, the first one with pseudo consoles.
const firstBuild = 17763

// system is a pseudo console with the program in it. The console draws what the program
// prints and writes the characters that show it to output.
type system struct {
	input, output *os.File
	process       *os.Process

	mu      sync.Mutex
	console windows.Handle // 0 when it is closed
}

func (t *Terminal) start(dir string, size Size, path string, args []string) error {
	if WindowsBuild() < firstBuild {
		return errors.New("a terminal needs Windows 10 1809 or newer")
	}
	// Other programs would inherit the pipes of os.Pipe.
	var typed, input, output, printed windows.Handle
	if err := windows.CreatePipe(&typed, &input, nil, 0); err != nil {
		return err
	}
	// The console has handles of its own.
	defer func() { _ = windows.CloseHandle(typed) }()
	t.input = os.NewFile(uintptr(input), "the input of a terminal")
	if err := windows.CreatePipe(&output, &printed, nil, 0); err != nil {
		_ = t.input.Close()
		return err
	}
	defer func() { _ = windows.CloseHandle(printed) }()
	t.output = os.NewFile(uintptr(output), "the output of a terminal")

	if err := windows.CreatePseudoConsole(size.coord(), typed, printed, 0, &t.console); err != nil {
		_ = t.input.Close()
		_ = t.output.Close()
		return err
	}
	if err := t.run(dir, path, args); err != nil {
		t.hangUp()
		t.release()
		return err
	}
	return nil
}

// run starts the program in the console. os/exec cannot: it has no way to name one.
func (t *Terminal) run(dir, path string, args []string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{path}, args...)))
	if err != nil {
		return err
	}
	var folder *uint16 // nil is that of this program
	if dir != "" {
		if folder, err = windows.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return err
	}
	defer attributes.Delete()
	// The value is the handle itself, where other attributes take a pointer to theirs.
	console := *(*unsafe.Pointer)(unsafe.Pointer(&t.console))
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, console, unsafe.Sizeof(t.console)); err != nil {
		return err
	}
	info := windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	info.Cb = uint32(unsafe.Sizeof(info))
	// With the flag and no handles the program gets those of the console. Without it a
	// server whose own output goes to a file hands that one on.
	info.Flags = windows.STARTF_USESTDHANDLES
	var started windows.ProcessInformation
	if err := windows.CreateProcess(name, line, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT,
		nil, folder, &info.StartupInfo, &started); err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(started.Thread) }()
	defer func() { _ = windows.CloseHandle(started.Process) }()
	t.process, err = os.FindProcess(int(started.ProcessId))
	return err
}

func (t *Terminal) follow() {
	t.code = -1
	if state, err := t.process.Wait(); err == nil {
		t.code = state.ExitCode()
	}
	close(t.done)
	// The console would stay without a program and its output would never end.
	t.closeConsole()
}

// closeConsole ends every program in the console. Before Windows 11 24H2 it returns only
// when all of them have ended and what the console still had to say is read.
func (t *Terminal) closeConsole() {
	t.mu.Lock()
	console := t.console
	t.console = 0
	t.mu.Unlock()
	if console != 0 {
		windows.ClosePseudoConsole(console)
	}
}

func (t *Terminal) Read(b []byte) (int, error) { return t.output.Read(b) }

func (t *Terminal) Write(b []byte) (int, error) { return t.input.Write(b) }

// Resize tells the program that its window has another size.
func (t *Terminal) Resize(size Size) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.console == 0 {
		return os.ErrClosed
	}
	return windows.ResizePseudoConsole(t.console, size.coord())
}

func (s Size) coord() windows.Coord {
	return windows.Coord{X: int16(min(s.Cols, math.MaxInt16)), Y: int16(min(s.Rows, math.MaxInt16))}
}

// hangUp reads on to the end, because nobody else has to after Close.
func (t *Terminal) hangUp() {
	go t.closeConsole()
	go func() {
		_, _ = io.Copy(io.Discard, t.output) // it ends with the console
		_ = t.output.Close()
	}()
}

func (t *Terminal) kill() { _ = t.process.Kill() }

func (t *Terminal) release() { _ = t.input.Close() }

// shells are PowerShell, the one that is installed separately first, and the command
// prompt, which every Windows has.
func shells() []string {
	return []string{"pwsh.exe", "powershell.exe", os.Getenv("ComSpec"), "cmd.exe"}
}

// WindowsBuild returns the build of this Windows, from which a screen knows how its
// consoles behave.
func WindowsBuild() uint32 {
	_, _, build := windows.RtlGetNtVersionNumbers()
	return build
}
