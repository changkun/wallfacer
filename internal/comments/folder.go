// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package comments

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"latere.ai/x/pkg/atomicfile"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/speccomment"
)

// A Thread is a conversation about lines of a file.
type Thread struct {
	ID string `json:"id"`
	// Folder is the name of the repository in the workspace, and Path the file in it, with
	// slashes.
	Folder string `json:"folder"`
	Path   string `json:"path"`
	// Removed is set when the lines are in the file as it was before the task.
	Removed bool               `json:"removed,omitzero"`
	Anchor  speccomment.Anchor `json:"anchor"`
	// Writer is the first part of the ID of the task that wrote the lines, or empty.
	Writer string    `json:"writer,omitempty"`
	Said   []Comment `json:"said"` // the first one first
	// Sent is how many of them an agent has been given.
	Sent int `json:"sent,omitzero"`
	// Task and Chat are who was given them last. One of them is empty.
	Task     string    `json:"task,omitempty"`
	Chat     string    `json:"chat,omitempty"`
	Resolved time.Time `json:"resolved,omitzero"`
}

// A Comment is what somebody says in a thread.
//
//ts:export ThreadComment
type Comment struct {
	ID string `json:"id"`
	// Agent is set when an agent says it, for the person if there is one. Its text is empty
	// when it has finished without a word.
	Agent bool `json:"agent,omitzero"`
	// Person is the ID of a member of a team, or empty for whoever uses this computer.
	Person string    `json:"person,omitempty"`
	Text   string    `json:"text"`
	At     time.Time `json:"at"`
}

// State is how far a thread has come. It follows from what was said.
//
//ts:export CommentState
type State string

// The states of a thread.
const (
	Open     State = "open"     // a person has said something that no agent was given
	Given    State = "given"    // an agent has it and has not answered
	Answered State = "answered" // an agent has the last word
	Resolved State = "resolved" // a person says that it is done
)

// State returns how far the thread has come.
func (t Thread) State() State {
	switch {
	case !t.Resolved.IsZero():
		return Resolved
	case slices.ContainsFunc(t.Said[min(t.Sent, len(t.Said)):], func(c Comment) bool { return !c.Agent }):
		return Open
	case len(t.Said) > 0 && t.Said[len(t.Said)-1].Agent:
		return Answered
	default:
		return Given
	}
}

var (
	// ErrNotFound is the answer for a thread that is not there.
	ErrNotFound = errors.New("there is no such comment")
	// ErrSent refuses to change what an agent has been given.
	ErrSent = errors.New("the comment was sent")
)

// A Folder has threads in a file: those on the changes of a task are with the task, and those
// on files of a workspace with the workspace. Two of the same folder may be used at once.
type Folder struct{ dir string }

// In returns the threads that are kept in dir, which need not exist.
func In(dir string) Folder { return Folder{dir} }

const file = "comments.json"

type kept struct {
	Threads []Thread `json:"threads"`
}

// changing makes reading a file and writing it again one step. The files are small, so all
// of them share it.
var changing sync.Mutex

func (f Folder) read() (kept, error) {
	var k kept
	data, err := os.ReadFile(filepath.Join(f.dir, file))
	if errors.Is(err, fs.ErrNotExist) {
		return k, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &k, jsonopt.Read)
	}
	if err != nil {
		return k, fmt.Errorf("read the comments: %w", err)
	}
	return k, nil
}

func (f Folder) change(do func(*kept) error) error {
	changing.Lock()
	defer changing.Unlock()
	k, err := f.read()
	if err != nil {
		return err // it is not replaced by one that lacks what cannot be read
	}
	if err := do(&k); err != nil {
		return err
	}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		return fmt.Errorf("store the comments: %w", err)
	}
	if err := atomicfile.WriteJSON(filepath.Join(f.dir, file), k, 0o600); err != nil {
		return fmt.Errorf("store the comments: %w", err)
	}
	return nil
}

// thread changes one thread and returns what it has become.
func (f Folder) thread(id string, do func(*Thread) error) (Thread, error) {
	var changed Thread
	err := f.change(func(k *kept) error {
		i := slices.IndexFunc(k.Threads, func(t Thread) bool { return t.ID == id })
		if i < 0 {
			return ErrNotFound
		}
		if err := do(&k.Threads[i]); err != nil {
			return err
		}
		changed = k.Threads[i]
		return nil
	})
	return changed, err
}

// Threads returns all threads, the first one first.
func (f Folder) Threads() ([]Thread, error) {
	k, err := f.read()
	return k.Threads, err
}

// Begin stores a thread with what a person says in it.
func (f Folder) Begin(t Thread, text string) (Thread, error) {
	t.ID, t.Said = speccomment.NewID(), []Comment{spoken(Comment{Text: text})}
	return t, f.change(func(k *kept) error {
		k.Threads = append(k.Threads, t)
		return nil
	})
}

func spoken(c Comment) Comment {
	c.ID, c.At, c.Text = speccomment.NewID(), time.Now().UTC(), strings.TrimSpace(c.Text)
	return c
}

// Say adds what a person says. A resolved thread is open again.
func (f Folder) Say(id, text string) (Thread, error) {
	return f.thread(id, func(t *Thread) error {
		t.Said, t.Resolved = append(t.Said, spoken(Comment{Text: text})), time.Time{}
		return nil
	})
}

// Rewrite gives a comment that no agent was given another text.
func (f Folder) Rewrite(id, comment, text string) (Thread, error) {
	return f.thread(id, func(t *Thread) error {
		i, err := t.unsent(comment)
		if err != nil {
			return err
		}
		t.Said[i].Text = strings.TrimSpace(text)
		return nil
	})
}

// Remove takes a comment away that no agent was given, and with the only one the thread.
func (f Folder) Remove(id, comment string) error {
	return f.change(func(k *kept) error {
		i := slices.IndexFunc(k.Threads, func(t Thread) bool { return t.ID == id })
		if i < 0 {
			return ErrNotFound
		}
		t := &k.Threads[i]
		at, err := t.unsent(comment)
		if err != nil {
			return err
		}
		if t.Said = slices.Delete(t.Said, at, at+1); len(t.Said) == 0 {
			k.Threads = slices.Delete(k.Threads, i, i+1)
		}
		return nil
	})
}

func (t *Thread) unsent(comment string) (int, error) {
	i := slices.IndexFunc(t.Said, func(c Comment) bool { return c.ID == comment })
	switch {
	case i < 0:
		return 0, ErrNotFound
	case i < t.Sent || t.Said[i].Agent:
		return 0, ErrSent
	}
	return i, nil
}

// Resolve says that a thread is done, or that it is not.
func (f Folder) Resolve(id string, done bool) (Thread, error) {
	return f.thread(id, func(t *Thread) error {
		t.Resolved = time.Time{}
		if done {
			t.Resolved = time.Now().UTC()
		}
		return nil
	})
}

// An Asked is a thread that an agent is asked about.
type Asked struct {
	No     int    `json:"no"` // no other thread of the same conversation has it
	Thread string `json:"thread"`
	// Words are what the agent and people read, see [Say]. Since is how many comments of the
	// thread had been sent before. Both are with the message only.
	Words string `json:"words,omitempty"`
	Since int    `json:"since,omitzero"`
}

// Give says that a task or a chat was given the threads. The other of the two is empty.
func (f Folder) Give(asked []Asked, task, chat string) error {
	ids, _ := byThread(asked)
	return f.each(ids, func(t *Thread) { t.Sent, t.Task, t.Chat = len(t.Said), task, chat })
}

// TakeBack undoes Give, because the message was taken back before the agent had it.
func (f Folder) TakeBack(asked []Asked) error {
	ids, since := byThread(asked)
	return f.each(ids, func(t *Thread) { t.Sent = min(t.Sent, since[t.ID]) })
}

func byThread(asked []Asked) (ids []string, since map[string]int) {
	since = map[string]int{}
	for _, a := range asked {
		ids, since[a.Thread] = append(ids, a.Thread), a.Since
	}
	return ids, since
}

// Answer stores what an agent says at the end of a turn, by the IDs of the threads. An empty
// text is that it has finished without a word, which counts only while an answer is due.
func (f Folder) Answer(said map[string]string) error {
	return f.each(slices.Collect(maps.Keys(said)), func(t *Thread) {
		text, last := said[t.ID], len(t.Said)-1
		if again := last >= 0 && t.Said[last].Agent && t.Said[last].Text == text; again || text == "" && t.State() != Given {
			return
		}
		t.Said = append(t.Said, spoken(Comment{Agent: true, Text: text}))
	})
}

// each changes those of the threads that are here. Without any, the file is not written.
func (f Folder) each(ids []string, do func(*Thread)) error {
	if len(ids) == 0 {
		return nil
	}
	threads, err := f.Threads()
	if err != nil || !slices.ContainsFunc(threads, func(t Thread) bool { return slices.Contains(ids, t.ID) }) {
		return err
	}
	return f.change(func(k *kept) error {
		for i := range k.Threads {
			if slices.Contains(ids, k.Threads[i].ID) {
				do(&k.Threads[i])
			}
		}
		return nil
	})
}
