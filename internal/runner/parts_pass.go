// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
)

// commit commits what the agents of the run have changed. wrong is what they have to do before
// that is possible, in the place of the verb of say.
func (x *taskRun) commit(ctx context.Context, say string) (wrong string, err error) {
	defer x.r.copies.Lock(x.id)()
	task, err := x.read()
	if err != nil {
		return "", err
	}
	err = x.r.commitAll(ctx, task, "")
	if first, ok := errors.AsType[*unready](err); ok {
		x.note(first.note)
		return fmt.Sprintf(say, first.text), nil
	}
	if err != nil {
		return "", err
	}
	x.shows.heads = readHeads(ctx, x.worktrees)
	return "", nil
}
