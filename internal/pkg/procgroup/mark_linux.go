// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package procgroup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// bootID is another one after each start of the system. The starts of processes count from
// there. A system without /proc has no marks.
func bootID() (string, error) {
	id, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if errors.Is(err, fs.ErrNotExist) {
		return "", errors.ErrUnsupported
	}
	return strings.TrimSpace(string(id)), err
}

func processOf(pid int) (process, error) {
	p, _, err := readStat(pid)
	return p, err
}

func membersOf(group int) ([]process, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var members []process
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		p, its, err := readStat(pid)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) || errors.Is(err, fs.ErrPermission) {
			continue // it has ended since, or is somebody else's and the system hides these
		}
		if err != nil {
			return nil, err
		}
		if its == group {
			members = append(members, p)
		}
	}
	return members, nil
}

// readStat reads what proc_pid_stat(5) describes. The name of the program comes first, in
// parentheses, and can have spaces and parentheses itself.
func readStat(pid int) (p process, group int, err error) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return process{}, 0, err
	}
	const state, pgrp, session, starttime = 0, 2, 3, 19 // after the name
	fields := strings.Fields(string(raw[strings.LastIndexByte(string(raw), ')')+1:]))
	if len(fields) <= starttime {
		return process{}, 0, fmt.Errorf("process %d has the state %q", pid, raw)
	}
	p = process{pid: pid, ended: fields[state] == "Z" || fields[state] == "X"}
	group, inGroup := strconv.Atoi(fields[pgrp])
	p.session, err = strconv.Atoi(fields[session])
	started, inTime := strconv.ParseUint(fields[starttime], 10, 64)
	p.started = started
	return p, group, errors.Join(inGroup, err, inTime)
}
