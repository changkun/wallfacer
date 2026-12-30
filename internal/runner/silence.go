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

// silence ends an agent that hangs. It hears what the agent prints and does not measure how
// long the agent works: one that goes on printing is never ended by it.
type silence struct {
	limit time.Duration
	timer *time.Timer
}

// hear ends an agent with a [silentError] when nothing is written to the silence for as long
// as limit; 0 is no limit. The caller stops it when the agent has ended.
func hear(limit time.Duration, end context.CancelCauseFunc) *silence {
	s := &silence{limit: limit}
	if limit > 0 {
		s.timer = time.AfterFunc(limit, func() { end(&silentError{limit}) })
	}
	return s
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
