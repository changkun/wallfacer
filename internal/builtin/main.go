// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Main does the [harness.Request] on its input and returns the exit code. environ has the key
// of the account. A run that fails says why in its last event.
func Main(ctx context.Context, in io.Reader, out, errs io.Writer, environ []string) int {
	ctx, end := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer end()
	var asked harness.Request
	if err := json.UnmarshalRead(in, &asked, jsonopt.Read); err != nil {
		_, _ = fmt.Fprintln(errs, "wallfacer agent is started by Wallfacer itself. It reads a request from its input:", err)
		return 2
	}
	told := &teller{to: out}
	last := run(ctx, asked, environ, told.tell)
	told.tell(last)
	switch {
	case told.err != nil:
		_, _ = fmt.Fprintln(errs, "write what the agent does:", told.err)
		return 1
	case last.Kind == harness.KindError:
		return 1
	}
	return 0
}

// teller writes events, one line each.
type teller struct {
	to  io.Writer
	err error // of the first line that could not be written
}

func (t *teller) tell(events ...harness.Event) {
	for _, e := range events {
		if t.err != nil {
			return
		}
		line, err := json.Marshal(e, jsonopt.Answer)
		if err == nil {
			_, err = t.to.Write(append(line, '\n'))
		}
		t.err = err
	}
}
