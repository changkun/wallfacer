// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package mention

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// Known is where an agent finds what a text names.
type Known struct {
	Store *store.Store
	For   *store.Principal // whose tasks they are
	// Leaves reports whether the agent knows of a task already.
	Leaves func(*store.Task) bool
	// Spec returns the title of a spec and the path at which the agent finds it.
	Spec func(path string) (title, at string, found bool)
}

// Tell returns what an agent has to know of the tasks and specs that texts name, each once: how a
// task is and where its work is, and where a spec is. The agent is told nothing of what does not
// exist, or is not for the person to see.
func (k Known) Tell(ctx context.Context, texts ...string) agentsession.Instructions {
	var told agentsession.Instructions
	add := func(about, text string) {
		// A task can be named by its whole ID and by the beginning of it.
		if !slices.ContainsFunc(told, func(i agentsession.Instruction) bool { return i.About == about }) {
			told = append(told, agentsession.Instruction{About: about, Text: text})
		}
	}
	for _, n := range In(strings.Join(texts, "\n")) {
		if n.Kind == Spec {
			if title, at, found := k.Spec(n.Of); found {
				add("spec:"+n.Of, fmt.Sprintf("The spec %q is in the file %s.", title, at))
			}
		} else if t, found := k.task(ctx, n.Of); found && !k.Leaves(&t) {
			add("task:"+t.ID.String(), fmt.Sprintf("The task %q (%s): %s.", t.Label(), t.ID.String()[:8], Standing(&t)))
		}
	}
	return told
}

func (k Known) task(ctx context.Context, named string) (store.Task, bool) {
	if store.IsShortID(named) {
		t, found := k.Store.FindShortID(ctx, k.For, named)
		return t.Task, found
	}
	id, err := uuid.Parse(named)
	if err != nil {
		return store.Task{}, false
	}
	t, found := k.Store.FindTask(ctx, k.For, id)
	return t.Task, found && t.DeletedAt == nil
}

// Standing tells an agent the state of a task and where its work is.
func Standing(t *store.Task) string {
	var said strings.Builder
	said.WriteString(string(t.Status))
	where := t.CommitHashes
	if len(where) == 0 {
		where = t.WorktreePaths
	}
	for _, folder := range slices.Sorted(maps.Keys(where)) {
		if len(t.CommitHashes) > 0 {
			fmt.Fprintf(&said, ", merged in %s as %s", folder, where[folder])
		} else if dir := where[folder]; workcopy.At(dir) == dir {
			fmt.Fprintf(&said, ", works in %s", dir)
		}
	}
	return said.String()
}
