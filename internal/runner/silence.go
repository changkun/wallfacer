// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"time"
)

// silentError is an agent that was ended because it had printed nothing for so long.
type silentError struct{ limit time.Duration }

func (e *silentError) Error() string {
	limit := e.limit.String()
	if hours := e.limit / time.Hour; hours > 1 && e.limit%time.Hour == 0 {
		limit = fmt.Sprintf("%d hours", hours)
	} else if minutes := e.limit / time.Minute; minutes > 1 && e.limit%time.Minute == 0 {
		limit = fmt.Sprintf("%d minutes", minutes)
	}
	return fmt.Sprintf("The agent did not respond for %s and was stopped.", limit)
}

// silence ends an agent that hangs, with a [silentError]. It hears what the agent prints and does
// not measure how long the agent works: one that goes on printing is never ended by it.
type silence struct {
	limit time.Duration // for which nothing may be written to it; 0 is no limit
	end   context.CancelCauseFunc
	timer *time.Timer // nil until begin, and without a limit
}

// begin starts to measure. The caller stops it when the agent has ended.
func (s *silence) begin() {
	if s.limit > 0 {
		s.timer = time.AfterFunc(s.limit, func() { s.end(&silentError{s.limit}) })
	}
}

func (s *silence) Write(p []byte) (int, error) {
	if s.timer != nil {
		s.timer.Reset(s.limit)
	}
	return len(p), nil
}

func (s *silence) stop() {
	if s.timer != nil {
		s.timer.Stop()
	}
}
