// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"crypto/rand"
	"maps"
	"net/url"
	"sync"
	"time"
)

// pageTicketLife is how long a ticket is good for. The second half of it is
// what a page has at least from the moment the console gets its address, enough
// for a deck that stays open over a working day.
const pageTicketLife = 12 * time.Hour

// pageTickets says which folder an address may read. A page
// that an agent wrote runs without the origin of the console, so the browser
// sends neither the key nor the cookie of the session with what the page loads.
// The address itself carries the permission instead: it is good for reading one
// folder, for a while, and for nothing else.
//
// The zero value is ready. Tickets are kept in memory only, so none outlives
// the server.
type pageTickets struct {
	mu   sync.Mutex
	open map[string]pageTicket
}

type pageTicket struct {
	folder string
	until  time.Time
}

// address returns where a browser can show a file of a folder for some hours. The page there
// can read what else is in the folder and is of a kind that pages are made of.
func (t *pageTickets) address(folder, name string) string {
	return (&url.URL{Path: "/page/" + t.issue(folder, time.Now()) + "/" + name}).String()
}

// issue returns a ticket for folder. The same one is given until half of its
// life is over, so that the addresses in a list do not change with each request.
func (t *pageTickets) issue(folder string, now time.Time) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	maps.DeleteFunc(t.open, func(_ string, ticket pageTicket) bool { return !now.Before(ticket.until) })
	for id, ticket := range t.open {
		if ticket.folder == folder && ticket.until.Sub(now) > pageTicketLife/2 {
			return id
		}
	}
	if t.open == nil {
		t.open = map[string]pageTicket{}
	}
	id := rand.Text()
	t.open[id] = pageTicket{folder: folder, until: now.Add(pageTicketLife)}
	return id
}

// folder returns the folder that the ticket id may read, or "" for none.
func (t *pageTickets) folder(id string, now time.Time) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if ticket, ok := t.open[id]; ok && now.Before(ticket.until) {
		return ticket.folder
	}
	return ""
}
