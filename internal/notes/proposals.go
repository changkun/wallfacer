// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"errors"
	"slices"

	"github.com/google/uuid"
)

// ErrNoProposal is the answer for a proposal that the note does not have.
var ErrNoProposal = errors.New("the note has no such proposal")

// Tasks is where the tasks are that proposals become.
type Tasks interface {
	// Has reports whether a task is there, also when it is done.
	Has(id string) bool
	// Make makes a task of a proposal of a note, whose Task is the ID that it gets.
	Make(note string, p Proposal) error
}

// Accept makes a task of a proposal. However often it is asked for, there is one task,
// and another one only when somebody has deleted that.
//
// The note names the task before it is made. When the server stops in between, the note
// names one that is not there, which counts as deleted.
func (f Folder) Accept(id, proposal string, tasks Tasks) (Note, error) {
	changing.Lock()
	defer changing.Unlock()
	n, err := f.read(id)
	if err != nil {
		return Note{}, err
	}
	p, err := n.proposal(proposal)
	if err != nil || p.Task != "" && tasks.Has(p.Task) {
		return n, err
	}
	before := *p
	p.Task, p.Dismissed = uuid.NewString(), false
	if err := f.writeRecord(id, n.Record); err != nil {
		return Note{}, err
	}
	if err := tasks.Make(id, *p); err != nil {
		*p = before
		return Note{}, errors.Join(err, f.writeRecord(id, n.Record))
	}
	return n, nil
}

// Dismiss puts a proposal aside, or takes it back.
func (f Folder) Dismiss(id, proposal string, dismissed bool) (Note, error) {
	return f.change(id, func(n *Note) error {
		p, err := n.proposal(proposal)
		if err == nil {
			p.Dismissed = dismissed
		}
		return err
	})
}

// FindSpecs links the open proposals of a note to the specs that have their title. A chat
// writes a spec at some time after a person asked for it, so nobody else says when it is
// there. One that has another title from then on stays linked.
func (f Folder) FindSpecs(id string, specs []Link) (Note, error) {
	changing.Lock()
	defer changing.Unlock()
	n, err := f.read(id)
	if err != nil {
		return Note{}, err
	}
	found := false
	for i := range n.Proposals {
		p := &n.Proposals[i]
		if !p.WantsSpec() {
			continue
		}
		title := letters(p.Title)
		if k := slices.IndexFunc(specs, func(l Link) bool { return letters(l.Title) == title }); k >= 0 {
			p.Spec, found = &specs[k], true
		}
	}
	if !found {
		return n, nil
	}
	return n, f.writeRecord(id, n.Record)
}

// proposal returns a proposal to change.
func (n *Note) proposal(id string) (*Proposal, error) {
	k := slices.IndexFunc(n.Proposals, func(p Proposal) bool { return p.ID == id })
	if k < 0 {
		return nil, ErrNoProposal
	}
	return &n.Proposals[k], nil
}
