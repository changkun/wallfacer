// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package notice tells the person something that they should know now, also when
// they do not look at wallfacer, or are not at their computer.
package notice

import (
	"context"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
)

// A Notice is a short message for the person.
//
//ts:export
type Notice struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	Path  string `json:"path,omitempty"` // the page of the console that it is about
	// Workspace is the ID of the one in which the page is, when it is one of a
	// workspace.
	Workspace string `json:"workspace,omitempty"`
	Call      string `json:"call,omitempty"` // the address of a call that begins
	// Waits says that the Inbox lists it for as long as it waits. The console has the number of
	// those in its navigation, so a page that somebody looks at shows no pop-up for it.
	Waits bool      `json:"waits,omitempty"`
	At    time.Time `json:"at"`
}

// Address is the path with the workspace in it, for a link that has nobody beside it who
// knows which one that is.
func (n Notice) Address() string {
	if n.Workspace == "" {
		return n.Path
	}
	to, err := url.Parse(n.Path)
	if err != nil {
		return n.Path
	}
	query := to.Query()
	query.Set("ws", n.Workspace)
	to.RawQuery = query.Encode()
	return to.String()
}

const (
	// keepFor is how long a notice that nobody could be shown is worth showing.
	keepFor = time.Hour
	// pageHolds is how many notices a page may be behind. One that is further behind
	// shows nothing any more.
	pageHolds = 16
)

// A Crier brings notices to the person: over a page of the console when one is open
// that can show them outside of its window, and else over the system, where that can.
type Crier struct {
	system func(context.Context, Notice) error // nil where the system shows none
	away   *Away                               // nil where nobody is told away from the computer
	record *Record                             // nil where what was said is not kept

	mu    sync.Mutex
	pages map[*page]struct{}
	// unseen are the notices that nothing could show. The next page gets them.
	unseen []Notice
}

type page struct {
	notices chan Notice
	shows   bool // also while the person looks at something else
}

// NewCrier returns a crier that has system show a notice while no page can. [System]
// returns that of this computer. Without one, a notice waits for the next page.
func NewCrier(system func(context.Context, Notice) error) *Crier {
	return &Crier{system: system, pages: map[*page]struct{}{}}
}

// HasSystem reports whether the system shows a notice while no page can.
func (c *Crier) HasSystem() bool { return c.system != nil }

// Follow has away get each notice too. It is called before the first one.
func (c *Crier) Follow(away *Away) { c.away = away }

// Keep has record keep each notice. It is called before the first one.
func (c *Crier) Keep(record *Record) { c.record = record }

// Told returns what the person was told lately, the newest first.
func (c *Crier) Told() ([]Notice, error) {
	if c.record == nil {
		return nil, nil
	}
	return c.record.List()
}

// Used says that the person is here, and so has seen what there was to see.
func (c *Crier) Used() {
	if c.away != nil {
		c.away.change(func() { c.away.used, c.away.waiting = time.Now(), nil })
	}
}

// Listen gives a page the notices until stop is called. shows says whether the page
// can show them while the person looks at something else.
func (c *Crier) Listen(shows bool) (notices <-chan Notice, stop func()) {
	p := &page{notices: make(chan Notice, pageHolds), shows: shows}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pages[p] = struct{}{}
	for _, n := range c.unseen {
		if time.Since(n.At) < keepFor {
			p.notices <- n
		}
	}
	c.unseen = nil
	return p.notices, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.pages, p)
	}
}

// Say shows a notice to the person. It sets its ID and time.
func (c *Crier) Say(ctx context.Context, n Notice) {
	n.ID, n.At = uuid.NewString(), time.Now()
	if c.record != nil { // before a page hears of it and asks for all
		c.record.add(n)
	}
	if c.away != nil {
		c.away.take(n)
	}
	c.mu.Lock()
	listened, shown := c.tellPages(n)
	c.mu.Unlock()
	if shown || c.systemShows(ctx, n) || listened {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// The system took its time to fail, and a page can have been opened meanwhile.
	if listened, _ = c.tellPages(n); listened {
		return
	}
	// The oldest go first. A page takes no more than it holds.
	c.unseen = append(c.unseen, n)
	c.unseen = slices.Clone(c.unseen[max(0, len(c.unseen)-pageHolds):])
}

// systemShows has the system show a notice, and reports whether it did.
func (c *Crier) systemShows(ctx context.Context, n Notice) bool {
	if c.system == nil {
		return false
	}
	if err := c.system(ctx, n); err != nil {
		logger.Main.Warn("notice: this computer shows no message", "error", err)
		return false
	}
	return true
}

// tellPages gives the notice to each page, and reports whether there was one, and one
// that shows it while the person looks at something else. The caller holds c.mu.
func (c *Crier) tellPages(n Notice) (listened, shown bool) {
	for p := range c.pages {
		select {
		case p.notices <- n:
			listened, shown = true, shown || p.shows
		default:
		}
	}
	return listened, shown
}
