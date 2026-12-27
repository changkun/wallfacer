// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package awake

import (
	"fmt"
	"runtime"
	"sync"

	"golang.org/x/sys/windows"
)

var setThreadExecutionState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")

const (
	continuous     = 0x80000000 // until the next call
	systemRequired = 0x00000001
)

// thread keeps the computer awake for as long as it lives, because Windows remembers the
// request for the thread that made it.
type thread struct {
	release chan struct{}
	ended   chan struct{}
	once    sync.Once
}

// System asks the operating system to stay awake.
func System() (Hold, error) {
	t := &thread{release: make(chan struct{}), ended: make(chan struct{})}
	failed := make(chan error, 1)
	go func() {
		defer close(t.ended)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		before, _, err := setThreadExecutionState.Call(continuous | systemRequired)
		if before == 0 {
			failed <- fmt.Errorf("keep the computer awake: %w", err)
			return
		}
		failed <- nil
		<-t.release
		_, _, _ = setThreadExecutionState.Call(continuous) // the request ends with the thread at the latest
	}()
	if err := <-failed; err != nil {
		return nil, err
	}
	return t, nil
}

func (t *thread) Ended() <-chan struct{} { return t.ended }

func (t *thread) Release() {
	t.once.Do(func() { close(t.release) })
	<-t.ended
}
