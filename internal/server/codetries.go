// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"maps"
	"net/http"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/server/directory"
)

// mostWrongCodes is how many codes that no computer waits with a person can enter
// in the time that a code works. Whoever hits upon the code of somebody else
// takes their computer into an organization of their own.
const mostWrongCodes = 10

// codeTries remembers when each person entered codes that were wrong. The count starts
// again with each process that serves, which is close enough: a code is one of 25 billion.
type codeTries struct {
	mu    sync.Mutex
	wrong map[string][]time.Time
}

// take counts a try as wrong until right says otherwise, so that many at one
// moment are counted too. It is false when the person has none left.
func (c *codeTries) take(person string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	over := time.Now().Add(-directory.JoinLife)
	maps.DeleteFunc(c.wrong, func(_ string, at []time.Time) bool { return !at[len(at)-1].After(over) })
	at := c.wrong[person]
	for len(at) > 0 && !at[0].After(over) {
		at = at[1:]
	}
	if len(at) >= mostWrongCodes {
		return false
	}
	if c.wrong == nil {
		c.wrong = map[string][]time.Time{}
	}
	c.wrong[person] = append(at, time.Now())
	return true
}

// right takes back the last try of a person.
func (c *codeTries) right(person string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	at := c.wrong[person]
	if len(at) < 2 {
		delete(c.wrong, person)
		return
	}
	c.wrong[person] = at[:len(at)-1]
}

// enteringCode passes on a request that has the code of a computer in its
// address.
func (s *Server) enteringCode(handle func(http.ResponseWriter, *http.Request, directory.Person)) func(http.ResponseWriter, *http.Request, directory.Person) {
	return func(w http.ResponseWriter, r *http.Request, who directory.Person) {
		if !s.codes.take(who.ID) {
			failTooManyCodes.Answer(w, r, nil)
			return
		}
		handle(w, r, who)
	}
}
