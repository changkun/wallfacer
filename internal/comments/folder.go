// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package comments

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/speccomment"
)

// A Thread is a conversation about lines of a file.
type Thread struct {
	ID string `json:"id"`
	// Folder is the repository: its name for the changes of a task, and its folder for a file
	// of the workspace. Path is the file in it, with slashes.
	Folder string `json:"folder"`
	Path   string `json:"path"`
	// Removed is set when the lines are in the file as it was before the task.
	Removed bool               `json:"removed,omitzero"`
	Anchor  speccomment.Anchor `json:"anchor"`
	// Writer is the ID of the task that wrote the lines, or empty.
	Writer string    `json:"writer,omitempty"`
	Said   []Comment `json:"said"` // the first one first
	// Sent is the ID of the last of them that an agent was given, or empty.
	Sent string `json:"sent,omitempty"`
	// Task and Chat are who was given them last. One of them is empty.
	Task     string    `json:"task,omitempty"`
	Chat     string    `json:"chat,omitempty"`
	Resolved time.Time `json:"resolved,omitzero"`
	// Shared is the repository, by its remote, when a team shares the thread. What people say
	// in it is at their server then, and a folder has only the rest, see [Folder.Follow].
	Shared string `json:"shared,omitempty"`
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
	// To is the ID of the last comment that an agent has read when it says this. A comment that
	// came while it was at work is not answered by it.
	To string `json:"to,omitempty"`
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
	case slices.ContainsFunc(t.Said[t.Had():], func(c Comment) bool { return !c.Agent }):
		return Open
	case len(t.Said) > 0 && t.Said[len(t.Said)-1].Agent:
		return Answered
	default:
		return Given
	}
}

// Had returns how many of what was said an agent has had, whatever became of it.
func (t Thread) Had() int {
	read := map[string]bool{t.Sent: true}
	for _, c := range t.Said {
		read[c.To] = true
	}
	had := 0
	for i, c := range t.Said {
		if read[c.ID] {
			had = i + 1
		}
	}
	return had
}

var (
	// ErrNotFound is the answer for a thread that is not there.
	ErrNotFound = errors.New("there is no such comment")
	// ErrSent refuses to change what an agent has been given.
	ErrSent = errors.New("the comment was sent")
)

// A Folder has threads in a file: those on the changes of a task are with the task, and those
// on files of a workspace with the workspace. Two of the same folder may be used at once.
type Folder struct {
	dir     string
	changed func()
}

// In returns the threads that are kept in dir, which need not exist. Each of changed is called
// when a thread is not as it was.
func In(dir string, changed ...func()) Folder {
	return Folder{dir, func() {
		for _, tell := range changed {
			tell()
		}
	}}
}

const file = "comments.json"

type kept struct {
	Threads []Thread `json:"threads"`
}

// changing makes reading a file and writing it again one step. The files are small, so all
// of them share it.
var changing sync.Mutex

func (f Folder) read() (kept, error) {
	var k kept
	data, err := wholefile.Read(filepath.Join(f.dir, file))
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
	if err := wholefile.WriteJSON(filepath.Join(f.dir, file), k, 0o600); err != nil {
		return fmt.Errorf("store the comments: %w", err)
	}
	f.changed()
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
	case i < t.Had() || t.Said[i].Agent:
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
	// Words are what the agent and people read, see [Say]. The last comment in them is Upto,
	// and Since is the last one that was sent before. All are with the message only.
	Words string `json:"words,omitempty"`
	Since string `json:"since,omitempty"`
	Upto  string `json:"upto,omitempty"`
}

// Give says that a task or a chat was given the threads. The other of the two is empty.
func (f Folder) Give(asked []Asked, task, chat string) error {
	return f.each(asked, func(t *Thread, a Asked) { t.Sent, t.Task, t.Chat = a.Upto, task, chat })
}

// TakeBack undoes Give, because the message was taken back before the agent had it.
func (f Folder) TakeBack(asked []Asked) error {
	return f.each(asked, func(t *Thread, a Asked) { t.Sent = min(t.Sent, a.Since) }) // later ones have later IDs
}

// Answer stores what an agent says at the end of a turn, by the IDs of the threads. An empty
// text is that it has finished without a word, which counts only while an answer is due.
func (f Folder) Answer(said map[string]string) error {
	return f.those(func(t Thread) bool { _, ok := said[t.ID]; return ok }, func(t *Thread) {
		text, last := said[t.ID], len(t.Said)-1
		if again := last >= 0 && t.Said[last].Agent && t.Said[last].Text == text; again || text == "" && t.State() != Given {
			return
		}
		t.Said = append(t.Said, spoken(Comment{Agent: true, Text: text, To: t.Sent}))
	})
}

// Free makes the threads open again whose answer will never come, because their agent is lost.
func (f Folder) Free(lost func(Thread) bool) error {
	return f.those(func(t Thread) bool { return t.Sent != "" && t.State() == Given && lost(t) }, func(t *Thread) {
		t.Sent, t.Task, t.Chat = "", "", "" // what it has answered stays answered
	})
}

// each changes those of the threads that are here.
func (f Folder) each(asked []Asked, do func(*Thread, Asked)) error {
	of := map[string]Asked{}
	for _, a := range asked {
		of[a.Thread] = a
	}
	return f.those(func(t Thread) bool { _, ok := of[t.ID]; return ok }, func(t *Thread) { do(t, of[t.ID]) })
}

// those changes the threads that are meant. Without any, the file is not written.
func (f Folder) those(meant func(Thread) bool, do func(*Thread)) error {
	threads, err := f.Threads()
	if err != nil || !slices.ContainsFunc(threads, meant) {
		return err
	}
	return f.change(func(k *kept) error {
		for i := range k.Threads {
			if meant(k.Threads[i]) {
				do(&k.Threads[i])
			}
		}
		return nil
	})
}

// Follow keeps what is only about this computer of threads that a team shares: how far an agent
// has come with them, and what it says until the server has it. Those about which nothing is
// left to keep go.
func (f Folder) Follow(shared []Thread) error {
	shared = slices.DeleteFunc(slices.Clone(shared), func(t Thread) bool { return t.Shared == "" })
	if len(shared) == 0 {
		return nil
	}
	return f.change(func(k *kept) error {
		k.Threads = slices.DeleteFunc(k.Threads, func(t Thread) bool { return t.Shared != "" && t.Sent == "" && len(t.Said) == 0 })
		for _, t := range shared {
			if !slices.ContainsFunc(k.Threads, func(h Thread) bool { return h.ID == t.ID }) {
				k.Threads = append(k.Threads, Thread{ID: t.ID, Folder: t.Folder, Path: t.Path, Shared: t.Shared})
			}
		}
		return nil
	})
}

// Drop removes what an agent has said in a thread that a team shares, because their server has
// it. The thread stays, also with nothing else to keep: it can be about to be given again.
func (f Folder) Drop(id string, said Comment) error {
	return f.change(func(k *kept) error {
		i := slices.IndexFunc(k.Threads, func(t Thread) bool { return t.ID == id })
		if i < 0 {
			return nil
		}
		t := &k.Threads[i]
		t.Said = slices.DeleteFunc(t.Said, func(c Comment) bool { return c.ID == said.ID })
		if len(t.Said) == 0 && t.Sent == said.To {
			t.Sent, t.Task, t.Chat = "", "", ""
		}
		return nil
	})
}

// Folders are all threads that one agent can be asked about.
type Folders []Folder

// Give is [Folder.Give] for threads of any of the folders.
func (f Folders) Give(asked []Asked, task, chat string) error {
	return f.each(func(f Folder) error { return f.Give(asked, task, chat) })
}

// TakeBack is [Folder.TakeBack] for threads of any of the folders.
func (f Folders) TakeBack(asked []Asked) error {
	return f.each(func(f Folder) error { return f.TakeBack(asked) })
}

// Answer is [Folder.Answer] for threads of any of the folders.
func (f Folders) Answer(said map[string]string) error {
	return f.each(func(f Folder) error { return f.Answer(said) })
}

func (f Folders) each(do func(Folder) error) error {
	var failed []error
	for _, folder := range f {
		failed = append(failed, do(folder))
	}
	return errors.Join(failed...)
}
