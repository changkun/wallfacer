// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !linux && !darwin

package procgroup

import (
	"errors"
	"time"
)

// MarkOf fails: this system has no marks of processes that this package knows.
func MarkOf(int) (Mark, error) { return Mark{}, errors.ErrUnsupported }

// Runs reports false, because no process here has a mark.
func (Mark) Runs() bool { return false }

// EndGroup fails, because no process here has a mark.
func (Mark) EndGroup(time.Duration) error { return errors.ErrUnsupported }
