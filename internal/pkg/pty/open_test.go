// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package pty

import (
	"bytes"
	"errors"
	"os"
	"testing"
)

// TestOpen verifies that Open returns two valid file descriptors
// (master and slave) without error.
func TestOpen(t *testing.T) {
	master, slave, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = master.Close() }()
	defer func() { _ = slave.Close() }()

	if master.Fd() == 0 {
		t.Fatal("master fd is 0")
	}
	if slave.Fd() == 0 {
		t.Fatal("slave fd is 0")
	}
}

// TestOpenPtmxError verifies that Open returns a wrapped error when the
// PTY multiplexer device cannot be opened.
func TestOpenPtmxError(t *testing.T) {
	origOpen := openPtmx
	t.Cleanup(func() { openPtmx = origOpen })

	openPtmx = func() (*os.File, error) {
		return nil, errors.New("synthetic ptmx error")
	}

	_, _, err := Open()
	if err == nil {
		t.Fatal("expected error when openPtmx fails")
	}
	if got := err.Error(); got != "pty: open /dev/ptmx: synthetic ptmx error" {
		t.Fatalf("unexpected error: %s", got)
	}
}

// TestOpenIoctlErrors verifies that Open returns wrapped errors when each
// ioctl call fails. The test cases are platform-specific (see
// open_darwin_test.go / open_linux_test.go).
func TestOpenIoctlErrors(t *testing.T) {
	for _, tt := range ioctlErrorCases {
		t.Run(tt.name, func(t *testing.T) {
			origIoctl := ioctl
			t.Cleanup(func() { ioctl = origIoctl })

			ioctl = func(fd, req, arg uintptr) error {
				if req == tt.failReq {
					return errors.New("injected ioctl error")
				}
				return origIoctl(fd, req, arg)
			}

			_, _, err := Open()
			if err == nil {
				t.Fatalf("expected error for %s failure", tt.name)
			}
			if got := err.Error(); len(got) < len(tt.wantMsg) || got[:len(tt.wantMsg)] != tt.wantMsg {
				t.Fatalf("expected error starting with %q, got %q", tt.wantMsg, got)
			}
		})
	}
}

// TestOpenSlaveError verifies that Open returns a wrapped error when the
// slave device cannot be opened.
func TestOpenSlaveError(t *testing.T) {
	origSlave := openSlave
	t.Cleanup(func() { openSlave = origSlave })

	openSlave = func(_ string) (*os.File, error) {
		return nil, errors.New("synthetic slave error")
	}

	_, _, err := Open()
	if err == nil {
		t.Fatal("expected error when openSlave fails")
	}
	if got := err.Error(); !bytes.Contains([]byte(got), []byte("open slave")) {
		t.Fatalf("expected 'open slave' in error, got %q", got)
	}
}
