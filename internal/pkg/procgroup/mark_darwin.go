// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package procgroup

import (
	"errors"

	"golang.org/x/sys/unix"
)

// bootID is empty: the starts of processes are times of day.
func bootID() (string, error) { return "", nil }

func processOf(pid int) (process, error) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return process{}, err
	}
	return read(info)
}

func membersOf(group int) ([]process, error) {
	infos, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", group)
	if err != nil {
		return nil, err
	}
	members := make([]process, 0, len(infos))
	for i := range infos {
		p, err := read(&infos[i])
		if err != nil {
			return nil, err
		}
		members = append(members, p)
	}
	return members, nil
}

// zombie is SZOMB of sys/proc.h, which the package unix lacks.
const zombie = 5

func read(info *unix.KinfoProc) (process, error) {
	at := info.Proc.P_starttime
	p := process{
		pid:     int(info.Proc.P_pid),
		started: uint64(at.Sec)*1_000_000 + uint64(at.Usec),
		ended:   info.Proc.P_stat == zombie,
	}
	if p.ended {
		return p, nil
	}
	session, err := unix.Getsid(p.pid)
	if errors.Is(err, unix.ESRCH) {
		p.ended = true // since it was asked for
		return p, nil
	}
	p.session = session
	return p, err
}
