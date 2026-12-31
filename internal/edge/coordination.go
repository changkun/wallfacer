// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// optIn is whether this computer may connect to the servers that people share work over.
// While it may not, nothing is sent and nothing is asked. The choice is in a file, so it is
// the same after a restart.
type optIn struct {
	on   atomic.Bool
	path string
}

func (o *optIn) is() bool { return o.on.Load() }

func (o *optIn) set(on bool) error {
	text := "0"
	if on {
		text = "1"
	}
	if err := wholefile.Write(o.path, []byte(text), 0o600); err != nil {
		return fmt.Errorf("keep whether this computer connects to servers: %w", err)
	}
	o.on.Store(on)
	return nil
}

// load takes the choice of the person, or, before there is one, what configured says, the
// value of WALLFACER_COORDINATION. Without either it is on: nothing is sent before somebody
// has joined an organization or signed in.
func (o *optIn) load(path, configured string) {
	o.path = path
	if text, err := os.ReadFile(path); err == nil {
		o.on.Store(strings.TrimSpace(string(text)) == "1")
		return
	}
	o.on.Store(!slices.Contains([]string{"0", "false", "FALSE", "no", "off"}, configured))
}

// commenter shows the person who is signed in at Latere to the server for comments. The sign-in
// itself goes to nobody: that server gets a token made out to it, which names the person.
type commenter struct {
	keeper   *login.Keeper
	audience string

	mu      sync.Mutex
	of      string    // whom the last token was of, and for which organization
	refused time.Time // when the sign-in service has given none for this sign-in, or zero
}

// refusedFor is how long the service is not asked again after it has given no token. That changes
// with another sign-in, or with a change at the service.
const refusedFor = 5 * time.Minute

func newCommenter(a account) *commenter {
	if a.keeper == nil {
		return nil
	}
	return &commenter{keeper: a.keeper, audience: a.audience}
}

func (c *commenter) signedIn() bool { return c.keeper.Who() != "" }

func (c *commenter) isRefused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.refused.IsZero()
}

// token returns what the server is shown, and false while there is nothing. When somebody else has
// signed in there is nothing for a moment: the connection of the one before ends with that.
func (c *commenter) token(ctx context.Context) (string, bool) {
	of := ""
	if who := c.keeper.Who(); who != "" {
		of = who + " " + c.keeper.Organization()
	}
	c.mu.Lock()
	another := c.of != "" && c.of != of
	if c.of != of {
		c.of, c.refused = of, time.Time{}
	}
	wait := of == "" || another || time.Since(c.refused) < refusedFor
	c.mu.Unlock()
	if wait {
		return "", false
	}
	token, err := c.keeper.Actor(ctx, c.audience)
	refused := errors.Is(err, login.ErrNotGiven)
	if refused {
		logger.Main.WarnContext(ctx, "the comments of others do not arrive: the sign-in service gives no token for their server", "error", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.of != of: // meanwhile
		return "", false
	case refused:
		c.refused = time.Now()
	case err == nil:
		c.refused = time.Time{}
	}
	return token, err == nil
}
