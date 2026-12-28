// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/coordinator/client"
	"latere.ai/x/wallfacer/internal/logger"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// commentServers says over which server the comments on specs go: the one that
// this computer has joined, or else the one that WALLFACER_COORDINATION_URL
// names, to which it shows a token of latere.ai. The zero value has neither.
type commentServers struct {
	joined *joinedServer
	// configured is the address in WALLFACER_COORDINATION_URL. There is no default:
	// the connector shows the server a token of the person, and no name is known to
	// be held by somebody whom that person trusts.
	configured string
	// latere returns the token for the configured server, and false when nobody is
	// signed in at latere.ai. It is nil when this computer has no such sign-in.
	latere func() (string, bool)
}

// any reports whether there is a server at all.
func (s *commentServers) any() bool {
	_, joined := s.membership()
	return joined || s.configured != ""
}

// membership returns the server that this computer has joined, or none.
func (s *commentServers) membership() (joining.Membership, bool) {
	if s.joined == nil {
		return joining.Membership{}, false
	}
	return s.joined.membership()
}

// access returns where to connect. A token goes to the server that it is for and
// to no other.
func (s *commentServers) access() (client.Access, bool) {
	if m, joined := s.membership(); joined {
		token := s.joined.tokenOf(m)
		return client.Access{URL: coordinator.Address(string(m.Server)), Token: token, Login: m.ID}, token != ""
	}
	if s.configured == "" || s.latere == nil {
		return client.Access{}, false
	}
	token, ok := s.latere()
	return client.Access{URL: s.configured, Token: token, Login: "latere.ai"}, ok
}

// joinedServer is the server that this computer has joined, as it is kept now:
// `wallfacer auth login --server` and `wallfacer auth logout` change it while
// this program runs.
type joinedServer struct {
	kept joining.Kept

	mu     sync.Mutex
	fault  string // what was last wrong with the file, which is said once
	of     string // id of the membership that token was read for
	token  string
	readAt time.Time
}

func (j *joinedServer) membership() (joining.Membership, bool) {
	all, err := j.kept.Memberships()
	j.mu.Lock()
	defer j.mu.Unlock()
	fault := ""
	if err != nil {
		fault = err.Error()
	}
	if fault != "" && fault != j.fault {
		logger.Main.Warn("coordination: the server of this computer is unknown; run 'wallfacer auth login --server' again", "error", err)
	}
	j.fault = fault
	if len(all) == 0 {
		return joining.Membership{}, false
	}
	return all[0], true
}

// tokenRetry is how long a token that could not be read is left alone. A keyring
// can ask the person to unlock it each time.
const tokenRetry = time.Minute

// tokenOf returns the token of a membership, or "" when it cannot be read. It is
// read once, because it does not change.
func (j *joinedServer) tokenOf(m joining.Membership) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.of == m.ID && (j.token != "" || time.Since(j.readAt) < tokenRetry) {
		return j.token
	}
	token, err := j.kept.Token(m)
	if err != nil {
		logger.Main.Warn("coordination: the token of the server cannot be read", "server", m.Server, "error", err)
	}
	j.of, j.token, j.readAt = m.ID, token, time.Now()
	return token
}
