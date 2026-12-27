// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards

import (
	"context"
	"encoding/json/v2"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// Own does something about who carries a task.
func (b *Boards) Own(ctx context.Context, c Caller, board, id string, change teamboard.OwnerChange) (teamboard.Task, error) {
	members, err := b.people.Within(ctx, c.Org)
	if err != nil {
		return teamboard.Task{}, err
	}
	computers, err := b.people.Edges(ctx, c.Person)
	if err != nil {
		return teamboard.Task{}, err
	}
	var changed task
	err = b.onTask(ctx, c, board, id, func(t tx, at *seenBoard, k *task) error {
		var err error
		switch change.Do {
		case teamboard.Take:
			_, stays := members[k.Owner]
			err = t.take(ctx, k, k.Owner == "" || k.Owner == change.From && (!stays || at.Owner == c.Person))
		case teamboard.Ask:
			if k.Owner != "" {
				return ErrTaken
			}
			err = t.ask(ctx, k, change.To)
		case teamboard.Decline:
			err = t.decline(ctx, k)
		case teamboard.GiveBack:
			err = t.giveBack(ctx, k, change)
		case teamboard.Carry:
			err = t.carry(k, slices.ContainsFunc(computers, func(e directory.Edge) bool { return e.ID == k.Computer }))
		default:
			err = ErrInvalid
		}
		changed = *k
		return err
	})
	return changed.seenBy(c), err
}

// take makes the caller the owner of a task, if they may take it from the one it has.
func (t tx) take(ctx context.Context, k *task, may bool) error {
	switch {
	case k.Owner == t.Person:
		return nil
	case !may:
		return ErrTaken
	case k.Status == teamboard.Done || k.Status == teamboard.Cancelled:
		return ErrAtWork
	}
	from := k.Owner
	k.Owner, k.Computer, k.Asked, k.AskedBy = t.Person, t.Computer, "", ""
	k.stand(teamboard.Standing{Status: teamboard.Backlog, Since: t.now, Pulls: []string{}}, t.now)
	return t.note(ctx, k, teamboard.Took, from, "")
}

// ask leaves the task to somebody who sees the board, if they want it.
func (t tx) ask(ctx context.Context, k *task, who string) error {
	sees, err := t.seenBy(ctx, k.Board)
	if err != nil {
		return err
	}
	if !sees[who] {
		return ErrCannotSee
	}
	if k.Status != teamboard.Backlog {
		return ErrAtWork
	}
	k.Asked, k.AskedBy = who, t.Person
	return t.note(ctx, k, teamboard.Asked, who, "")
}

// decline is the answer no. Whoever has asked can take the question back in the same way.
func (t tx) decline(ctx context.Context, k *task) error {
	if k.Asked == "" || k.Asked != t.Person && k.AskedBy != t.Person {
		return ErrNotYours
	}
	k.Asked, k.AskedBy = "", ""
	return t.note(ctx, k, teamboard.Declined, "", "")
}

// giveBack leaves a task that the caller owns to others, with the work that is at the
// host. What only their computer has, only this computer can give.
func (t tx) giveBack(ctx context.Context, k *task, change teamboard.OwnerChange) error {
	switch {
	case k.Owner != t.Person:
		return ErrNotYours
	case k.Computer != "" && k.Computer != t.Computer:
		return ErrElsewhere
	case k.Status == teamboard.Done || k.Status == teamboard.Cancelled:
		return ErrAtWork
	}
	if len(change.Work) > 0 {
		if len(change.Work) > mostRepositories || slices.ContainsFunc(change.Work, isNoWork) {
			return ErrInvalid
		}
		work, err := json.Marshal(change.Work, jsonopt.Write)
		if err != nil {
			return err
		}
		k.Work = string(work)
	}
	k.Owner, k.Computer = "", ""
	k.stand(teamboard.Standing{Status: teamboard.Backlog, Since: t.now, Pulls: []string{}}, t.now)
	if err := t.note(ctx, k, teamboard.GaveBack, "", ""); err != nil || change.To == "" {
		return err
	}
	return t.ask(ctx, k, change.To)
}

func isNoWork(w teamboard.Work) bool {
	return w.Repository == "" || w.Branch == "" || w.Commit == "" || w.Pull != nil && !strings.HasPrefix(w.Pull.URL, "https://")
}

// carry says that the computer of the caller works on a task that they own. The first one
// has it, until it is given back or this computer leaves the organization.
func (t tx) carry(k *task, isCarried bool) error {
	switch {
	case t.Computer == "":
		return ErrInvalid
	case k.Owner != t.Person:
		return ErrNotYours
	case isCarried && k.Computer != t.Computer:
		return ErrElsewhere
	}
	k.Computer = t.Computer
	return nil
}

// Report takes how a task stands from the computer that works on it.
func (b *Boards) Report(ctx context.Context, c Caller, board, id string, stands teamboard.Standing) error {
	stands, err := cleanStanding(stands)
	if err != nil {
		return err
	}
	return b.onTask(ctx, c, board, id, func(t tx, _ *seenBoard, k *task) error {
		if k.Owner != c.Person || k.Computer == "" || k.Computer != c.Computer {
			return ErrNotYours
		}
		was := k.Status
		k.stand(stands, t.now)
		if k.Status == was {
			return nil
		}
		switch {
		case k.Status == teamboard.Done:
			return t.note(ctx, k, teamboard.Finished, "", "")
		case k.Status == teamboard.Cancelled:
			return t.note(ctx, k, teamboard.CalledOff, "", "")
		case was == teamboard.Backlog:
			return t.note(ctx, k, teamboard.Started, "", "")
		}
		return nil
	})
}

func (k *task) stand(s teamboard.Standing, now time.Time) {
	k.Status, k.Since, k.NeedsPerson, k.Pulls, k.Leaves = s.Status, s.Since, s.NeedsPerson, s.Pulls, never
	if s.Status == teamboard.Done || s.Status == teamboard.Cancelled {
		k.Leaves, k.Work = now.Add(overIsNews), ""
	}
}

const mostPulls = 20

var statuses = []string{
	teamboard.Backlog, teamboard.InProgress, teamboard.Waiting, teamboard.Committing, teamboard.Done, teamboard.Failed, teamboard.Cancelled,
}

// cleanStanding checks what a computer says before others see it: an address could be a
// script.
func cleanStanding(s teamboard.Standing) (teamboard.Standing, error) {
	if !slices.Contains(statuses, s.Status) {
		return teamboard.Standing{}, ErrInvalid
	}
	pulls := slices.DeleteFunc(slices.Clone(s.Pulls), func(address string) bool { return !strings.HasPrefix(address, "https://") })
	s.Pulls = append([]string{}, pulls[:min(len(pulls), mostPulls)]...)
	s.Since = s.Since.UTC().Truncate(time.Microsecond)
	return s, nil
}
