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

	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// A Book has the rules of the organization that this computer has joined, and says which of
// them hold where. It keeps the last ones on the disk, so that they hold without a network.
// A nil Book has none.
type Book struct {
	path    string        // of the rules
	spent   string        // the path of the ledger
	joined  func() string // see [Open]
	origins coordinator.Origins

	mu     sync.Mutex
	held   held
	ledger ledger
}

// held is what the file of a book has.
type held struct {
	Computer string `json:"computer"` // which has been given them, see [Open]
	Given
}

// Open reads the book that is kept in a folder. joined returns the ID that this computer has at the server
// that it has joined, and "" when it has joined none. Rules that were given to it under
// another one do not hold any more.
//
// With an error the book is there all the same. It is empty until the server gives the rules
// again, and counts from now on in a ledger of another name, which the server adds to the
// one that cannot be read.
func Open(dir string, joined func() string) (*Book, error) {
	b := &Book{path: filepath.Join(dir, "rules.json"), spent: filepath.Join(dir, "spent.json"), joined: joined}
	var noRules, noLedger error
	b.held, noRules = readHeld(b.path)
	b.ledger, noLedger = readLedger(b.spent)
	return b, errors.Join(noRules, noLedger)
}

func readHeld(path string) (held, error) {
	var h held
	text, err := wholefile.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return h, nil
	}
	if err == nil {
		err = json.Unmarshal(text, &h, jsonopt.Read)
	}
	if err != nil {
		return held{}, fmt.Errorf("read the rules of the organization: %w", err)
	}
	return h, nil
}

// Given returns the rules as the server has given them, or the zero value.
func (b *Book) Given() Given {
	if b == nil {
		return Given{}
	}
	b.mu.Lock()
	held := b.held
	b.mu.Unlock()
	if held.Computer == "" || held.Computer != b.joined() {
		return Given{}
	}
	return held.Given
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
	if reflect.DeepEqual(now, b.held) {
		return false, nil
	}
	if err := wholefile.WriteJSON(b.path, now, 0o600); err != nil {
		return false, fmt.Errorf("keep the rules of the organization: %w", err)
	}
	b.held = now
	return true, nil
}

// Leave forgets the rules, for a computer that has left its server. It reports whether there
// were any. What was spent stays, for when it joins the same organization again.
func (b *Book) Leave() (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.held.Computer == "" {
		return false, nil
	}
	if err := os.Remove(b.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("forget the rules of the organization: %w", err)
	}
	b.held = held{}
	return true, nil
}

// Of returns the rules for work in these folders: all of them when one is a repository that
// they are about, because a task works in each of its folders. Otherwise it is the zero
// value.
func (b *Book) Of(folders ...string) Rules {
	given := b.Given()
	if slices.ContainsFunc(folders, func(folder string) bool {
		return len(given.Rules.Repositories) > 0 && given.Rules.areAbout(b.origins.Of(folder))
	}) {
		return given.Rules
	}
	return Rules{}
}

// Way returns how work for a branch of the repository in folder lands, when a person has
// chosen a way and made some exceptions. Only the main branch of the remote is the team's.
func (b *Book) Way(folder, branch string, chosen shipchoice.Land, exceptions []Exception) shipchoice.Land {
	way := b.Of(folder).Without(exceptions).Way(chosen)
	if way == chosen || branch != gitutil.RemoteDefaultBranch(folder) {
		return chosen
	}
	return way
}
