// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package rules

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// A Book has the rules of the organizations that this computer has joined, and says which of
// them hold where. That is up to the repository and not to the workspace, so nobody gets
// around them with a workspace of their own. It keeps the last ones on the disk, so that they
// hold without a network. A nil Book has none.
type Book struct {
	path    string          // of the rules
	spent   string          // the path of the ledger
	joined  func() []string // see [Open]
	origins *coordinator.Origins

	mu     sync.Mutex
	held   []held // replaced as a whole
	ledger ledger
}

// held are the rules of one organization in the file of a book.
type held struct {
	Computer string `json:"computer"` // which has been given them, see [Open]
	Given
}

// Open reads the book that is kept in a folder. joined returns the IDs that this computer has
// at the servers of the organizations that it has joined, one for each, and the one of the
// organization that it joined first at the beginning. Rules that were given to it under
// another ID do not hold any more. repositoryOf returns the repository that a folder is checked
// out from, as coordinator.RepoKey does, and is asked again only after some minutes.
//
// With an error the book is there all the same. It is empty until the server gives the rules
// again, and counts from now on in a ledger of another name, which the server adds to the
// one that cannot be read.
func Open(dir string, joined func() []string, repositoryOf func(folder string) string) (*Book, error) {
	b := &Book{
		path: filepath.Join(dir, "rules.json"), spent: filepath.Join(dir, "spent.json"),
		joined: joined, origins: coordinator.NewOrigins(repositoryOf),
	}
	var noRules, noLedger error
	b.held, noRules = readHeld(b.path)
	b.ledger, noLedger = readLedger(b.spent)
	return b, errors.Join(noRules, noLedger)
}

func readHeld(path string) ([]held, error) {
	var h []held
	text, err := wholefile.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return h, nil
	}
	if err == nil {
		err = json.Unmarshal(text, &h, jsonopt.Read)
	}
	if err != nil {
		return nil, fmt.Errorf("read the rules of the organizations: %w", err)
	}
	return h, nil
}

// Given returns the rules as a server has given them to this computer, which has an ID there,
// or the zero value.
func (b *Book) Given(computer string) Given {
	b.mu.Lock()
	defer b.mu.Unlock()
	if i := at(b.held, computer); i >= 0 {
		return b.held[i].Given
	}
	return Given{}
}

func at(all []held, computer string) int {
	return slices.IndexFunc(all, func(h held) bool { return h.Computer == computer })
}

// Take puts what the server has given a computer in the place of what there was, and
// reports whether that was different.
func (b *Book) Take(computer string, given Given) (bool, error) {
	var err error
	// Whoever wrote to the server need not have asked it, so it is looked at here again.
	if given.Rules, err = given.Rules.Tidy(); err != nil {
		return false, fmt.Errorf("the rules of %s cannot be read by this version of Wallfacer: %w", given.Organization, err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := held{computer, given}
	next := append(slices.Clone(b.held), now)
	if i := at(b.held, computer); i >= 0 {
		if reflect.DeepEqual(now, b.held[i]) {
			return false, nil
		}
		next = slices.Concat(b.held[:i], []held{now}, b.held[i+1:])
	}
	if err := wholefile.WriteJSON(b.path, next, 0o600); err != nil {
		return false, fmt.Errorf("keep the rules of an organization: %w", err)
	}
	b.held = next
	return true, nil
}

// Leave forgets the rules of the organizations that this computer has left, and reports
// whether there were any. What was spent stays, for when it joins one of them again.
func (b *Book) Leave() (bool, error) {
	joined := b.joined()
	b.mu.Lock()
	defer b.mu.Unlock()
	left := slices.DeleteFunc(slices.Clone(b.held), func(h held) bool { return !slices.Contains(joined, h.Computer) })
	if len(left) == len(b.held) {
		return false, nil
	}
	if err := wholefile.WriteJSON(b.path, left, 0o600); err != nil {
		return false, fmt.Errorf("forget the rules of an organization: %w", err)
	}
	b.held = left
	return true, nil
}

// From returns the rules for work in these folders, with the organization that they are of:
// all of them when one is a repository that they are about, because a task works in each of
// its folders. Of two organizations it is the one that was joined first. Without any it is the
// zero value.
func (b *Book) From(folders ...string) Given {
	if b == nil || len(folders) == 0 {
		return Given{}
	}
	for _, computer := range b.joined() {
		given := b.Given(computer)
		if len(given.Rules.Repositories) > 0 && slices.ContainsFunc(folders, func(folder string) bool {
			return given.Rules.areAbout(b.origins.Of(folder))
		}) {
			return given
		}
	}
	return Given{}
}

// Of returns the rules of [Book.From].
func (b *Book) Of(folders ...string) Rules { return b.From(folders...).Rules }

// Way returns how work in folder lands, when a person has chosen a way and made some exceptions.
// Only the main branch of the remote is the team's. Whether the work is for that one is only
// asked when a rule would change the way.
func (b *Book) Way(folder string, chosen shipchoice.Land, exceptions []Exception, forMain func() bool) shipchoice.Land {
	way := b.Of(folder).Without(exceptions).Way(chosen)
	if way == chosen || !forMain() {
		return chosen
	}
	return way
}
