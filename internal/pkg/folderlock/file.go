// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package folderlock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"latere.ai/x/pkg/wait"
)

// askEvery is how often a file that somebody else has is asked for again. The system could wait
// for it, but would not stop when ctx ends.
const askEvery = 25 * time.Millisecond

// Wait takes the lock of a file for the caller alone, in this process and in all others. While
// somebody has it, it waits until ctx ends, and then returns [ErrInUse]. The file is made, and
// says nothing by being there.
func Wait(ctx context.Context, file string) (*Lock, error) {
	for {
		held, err := takeFile(file, true)
		if !errors.Is(err, ErrInUse) {
			return held, err
		}
		if stopped := wait.Sleep(ctx, askEvery); stopped != nil {
			return nil, fmt.Errorf("%w: %w", err, stopped)
		}
	}
}

func takeFile(name string, alone bool) (*Lock, error) {
	file, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", name, err)
	}
	if err := lock(file, alone); err != nil {
		_ = file.Close() // nothing was written
		return nil, fmt.Errorf("lock %s: %w", name, err)
	}
	return &Lock{file}, nil
}
