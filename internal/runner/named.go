// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"path/filepath"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/mention"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

// tellOfNamed returns what the agents of a task have to know of the other tasks and the specs
// that its prompt and the messages name, as far as its owner may see them.
func (x *taskRun) tellOfNamed(given []store.Message) agentsession.Instructions {
	texts := []string{x.task.Prompt}
	for _, m := range given {
		texts = append(texts, m.Said())
	}
	return mention.Known{
		Store:  x.store,
		For:    ownerOf(x.ctx, x.store, x.id),
		Leaves: func(t *store.Task) bool { return t.ID == x.id },
		Spec:   x.findSpec,
	}.Tell(x.ctx, texts...)
}

// findSpec returns the title of a spec and where the agent finds it: in its own copy of the
// repository, whose files are where those of the repository are, or outside of it.
func (x *taskRun) findSpec(path string) (title, at string, found bool) {
	if x.r.workspaceManager == nil {
		return "", "", false
	}
	places := x.r.workspaceManager.SpecPlaces(x.r.homeOf(x.id).key)
	f, found := spec.Find(places, path)
	if !found {
		return "", "", false
	}
	at = f.Abs
	if _, in := f.Within(); in {
		if rel, err := filepath.Rel(f.Folder, f.Abs); err == nil {
			at = filepath.ToSlash(rel)
		}
		if len(places) > 1 {
			at += " of " + filepath.Base(f.Folder)
		}
	}
	return f.Title(), at, true
}

// toldOfNamed returns what a conversation has been told of what texts name, after a turn. A new
// conversation has nothing of the one before it.
func (x *taskRun) toldOfNamed(talk store.Conversation) map[string]string {
	if talk.ID == "" {
		talk.Named = nil
	}
	return x.named.After(talk.Named)
}
