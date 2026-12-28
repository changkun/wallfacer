// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package teamboard

import "slices"

// An Act is something on a board that not everybody who sees it may do. All else they may.
//
//ts:export BoardAct
type Act string

// The acts.
const (
	// ActWork is all that is done with a task by whoever has it: to start and stop its agent,
	// to answer it, to change the text by then, to say how it stands and to hand it over.
	ActWork     Act = "work"
	ActTake     Act = "take"     // a task from the one who has it
	ActAnswer   Act = "answer"   // the question whether somebody takes a task, or take it back
	ActWithdraw Act = "withdraw" // a task from the board
	ActUnshare  Act = "unshare"  // a note
	ActProject  Act = "project"  // change the name, the goal and the lead of a project, close and open it
	ActBoard    Act = "board"    // change the name, the owner and the keys of the board, and take it down
)

// A Part is what somebody is to that which an act is about.
//
//ts:export BoardPart
type Part string

// The parts.
const (
	PartOwner    Part = "owner" // of the task
	PartReporter Part = "reporter"
	PartAsked    Part = "asked" // whether they take the task
	PartAsker    Part = "asker"
	PartAuthor   Part = "author" // who has shared the note
	PartLead     Part = "lead"   // of the project
	PartHolder   Part = "holder" // the owner of the board
)

// RightsTable has for each act the parts that may do it.
//
//ts:export BoardRights
type RightsTable map[Act][]Part

// Rights is the one table of them. Consoles get it with each [View].
//
// Whoever holds the larger thing can do what the holder of the smaller one can, so that nothing
// is stuck while a lead is away. Only the work on a task is up to its owner alone.
var Rights = RightsTable{
	ActWork:     {PartOwner},
	ActTake:     {PartLead, PartHolder},
	ActAnswer:   {PartAsked, PartAsker},
	ActWithdraw: {PartReporter, PartLead, PartHolder},
	ActUnshare:  {PartAuthor, PartLead, PartHolder},
	ActProject:  {PartLead, PartHolder},
	ActBoard:    {PartHolder},
}

// Held says who holds what an act is about, by the IDs of the people.
type Held map[Part]string

// May reports whether a person may do something. Whether it is possible at the moment, as when a
// task is over, is another question.
//
// Somebody who has gone, see [Person], holds nothing. They ask for nothing either, so this only
// matters to what is there for whoever takes it: their tasks and their boards.
func May(person string, do Act, held Held) bool {
	return person != "" && slices.ContainsFunc(Rights[do], func(p Part) bool { return held[p] == person })
}

// LeadOf returns who leads a project of a board, which is the owner of the board when nobody
// else does.
func (v View) LeadOf(project string) string {
	i := slices.IndexFunc(v.Projects, func(p Project) bool { return p.ID == project })
	if i >= 0 && v.Projects[i].Lead != "" && !v.HasGone(v.Projects[i].Lead) {
		return v.Projects[i].Lead
	}
	return v.Board.Owner
}

// HasGone reports whether somebody whom the board names holds nothing any more.
func (v View) HasGone(person string) bool {
	return slices.ContainsFunc(v.People, func(p Person) bool { return p.ID == person && p.Gone })
}
