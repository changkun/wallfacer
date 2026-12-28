// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package preview starts the programs of an app in a folder, says where its page is, and
// ends them with everything that they started. It knows folders and commands, and nothing
// of tasks.
package preview

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/pkg/livelog"
)

const (
	// AtOnce is how many previews run on a computer at the same time.
	AtOnce = 6
	// longest is how long one runs. A forgotten one would empty the battery for days.
	longest = 8 * time.Hour
	// outputKept is how much of what a program prints is kept.
	outputKept = 256 << 10
)

// A Phase is how far a program is.
//
//ts:export PreviewPhase
type Phase string

// The phases of a program.
const (
	Preparing Phase = "preparing"
	Starting  Phase = "starting"
	Running   Phase = "running" // its page answers, or it has none after some time
	Ended     Phase = "ended"
)

// An End is why a program has ended without having been told to.
//
//ts:export PreviewEnd
type End string

// The ends of a program.
const (
	EndedItself     End = "itself"
	EndedPreparing  End = "preparing"   // the command before the first start failed
	EndedNotStarted End = "not_started" // there was nothing to run, or nowhere
	EndedTime       End = "time"        // it ran as long as one may
)

// ProgramState is how a program of a preview stands.
//
//ts:export PreviewProgram
type ProgramState struct {
	Name  string `json:"name"`
	Phase Phase  `json:"phase"`
	// Address is that of the page, or empty while there is none.
	Address string `json:"address,omitzero"`
	// Framed is whether the page allows to be shown inside another one.
	Framed bool `json:"framed"`
	End    End  `json:"end,omitzero"`
	Code   *int `json:"code,omitzero"` // of the exit, once the program has ended by itself
}

// State is how a preview stands.
//
//ts:export Preview
type State struct {
	Of        string         `json:"of"` // the id of a task, or Folder
	StartedAt time.Time      `json:"started_at"`
	Programs  []ProgramState `json:"programs"`
}

// Folder stands in the place of a task for the folders of a workspace as they are.
const Folder = "folder"

// A Key names a preview. There is one at a time for each.
type Key struct {
	Workspace string
	Of        string // the id of a task, or Folder
}

// Preparation is when the commands before the first start run.
type Preparation int

// The answers to it.
const (
	PrepareOnce  Preparation = iota // where they have not run yet
	PrepareAgain                    // also where they have
	PrepareNever                    // the person has prepared the folder
)

// An App is what a preview starts.
type App struct {
	Label    string // for the person, when others run already
	Programs []Place
	Prepare  Preparation
}

var (
	// ErrClosed says that no preview starts any more.
	ErrClosed = errors.New("the previews have ended")

	errStopped = errors.New("the preview was stopped")
	errTime    = errors.New("the preview ran as long as one may")
)

// A FullError says that AtOnce previews run already, and which.
type FullError struct{ Running []string }

func (e *FullError) Error() string {
	return fmt.Sprintf("%d previews run already: %s", len(e.Running), strings.Join(e.Running, "; "))
}

// Previews are those of this computer.
type Previews struct {
	changed *pubsub.Hub[struct{}]

	mu       sync.Mutex
	open     map[Key]*preview
	prepared map[preparation]bool
	avoid    []int // ports where no page of a preview is
	closed   bool
}

// preparation is a command that ran in a folder.
type preparation struct{ dir, command string }

// preview is one from its start to its end. Another start for the same key makes another
// one.
type preview struct {
	key      Key
	label    string
	started  time.Time
	programs []*program
	stop     func(cause error)
	ended    chan struct{} // closed when nothing of it runs
}

// end stops the preview and returns when nothing of it runs.
func (v *preview) end() {
	v.stop(errStopped)
	<-v.ended
}

// New returns previews of which none runs.
func New() *Previews {
	return &Previews{
		changed: pubsub.NewHub(pubsub.WithReplayCapacity[struct{}](0)),
		open:    map[Key]*preview{}, prepared: map[preparation]bool{},
	}
}

// Avoid says that a port is that of something else, so that no program is taken for it
// when it prints the address.
func (p *Previews) Avoid(port int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.avoid = append(p.avoid, port)
}

// Watch returns a channel that is told of every change, until stop is called.
func (p *Previews) Watch() (changed <-chan struct{}, stop func()) {
	id, changed := p.changed.SubscribeWake()
	return changed, func() { p.changed.UnsubscribeWake(id) }
}

// Of returns the previews of a workspace.
func (p *Previews) Of(workspace string) []State {
	p.mu.Lock()
	defer p.mu.Unlock()
	states := []State{}
	for key, v := range p.open {
		if key.Workspace != workspace {
			continue
		}
		s := State{Of: key.Of, StartedAt: v.started, Programs: make([]ProgramState, 0, len(v.programs))}
		for _, prog := range v.programs {
			s.Programs = append(s.Programs, prog.state)
		}
		states = append(states, s)
	}
	slices.SortFunc(states, func(a, b State) int { return cmp.Compare(a.Of, b.Of) })
	return states
}

// Output returns what a program of a preview prints, from what is left of its beginning
// on.
func (p *Previews) Output(key Key, name string) (*livelog.Reader, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if v := p.open[key]; v != nil {
		for _, prog := range v.programs {
			if prog.Name == name {
				return prog.log.NewReader(), true
			}
		}
	}
	return nil, false
}

// Start starts the programs of an app and returns before they run. A preview that is there
// ends first, and its programs keep their ports, so that a page that is open goes on. It
// fails with a FullError when enough others run.
func (p *Previews) Start(key Key, app App) error {
	next, run := p.newPreview(key, app)
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return ErrClosed
	}
	if others := p.runningBeside(key); len(others) >= AtOnce {
		p.mu.Unlock()
		return &FullError{Running: others}
	}
	before := p.open[key]
	p.open[key] = next
	p.mu.Unlock()
	p.changed.Publish(struct{}{})
	go run(before)
	return nil
}

func (p *Previews) runningBeside(key Key) []string {
	var others []string
	for k, v := range p.open {
		if k != key && slices.ContainsFunc(v.programs, func(prog *program) bool { return prog.state.Phase != Ended }) {
			others = append(others, v.label)
		}
	}
	slices.Sort(others)
	return others
}

// Stop ends a preview and puts it away. It returns when nothing of it runs, and reports
// false when there was none.
func (p *Previews) Stop(key Key) bool {
	return p.endAll(func(v *preview) bool { return v.key == key }) > 0
}

// StopOf ends the previews of a workspace, and returns when nothing of them runs.
func (p *Previews) StopOf(workspace string) {
	p.endAll(func(v *preview) bool { return v.key.Workspace == workspace })
}

// RunsIn reports whether a preview runs in dir or below it.
func (p *Previews) RunsIn(dir string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, v := range p.open {
		if v.isIn(dir) && !v.hasEnded() {
			return true
		}
	}
	return false
}

// StopIn ends the previews that run in dir or below it. It is for a folder that will be
// deleted, and returns when nothing uses it any more.
func (p *Previews) StopIn(dir string) {
	p.endAll(func(v *preview) bool { return v.isIn(dir) })
	p.mu.Lock()
	defer p.mu.Unlock()
	maps.DeleteFunc(p.prepared, func(done preparation, _ bool) bool { return isIn(done.dir, dir) })
}

// Close ends all previews, and no other starts.
func (p *Previews) Close() {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	p.endAll(func(*preview) bool { return true })
}

// endAll ends the previews that fn picks, all at the same time.
func (p *Previews) endAll(fn func(*preview) bool) int {
	p.mu.Lock()
	var picked []*preview
	for key, v := range p.open {
		if fn(v) {
			picked = append(picked, v)
			delete(p.open, key)
		}
	}
	p.mu.Unlock()
	for _, v := range picked {
		v.stop(errStopped)
	}
	for _, v := range picked {
		<-v.ended
	}
	if len(picked) > 0 {
		p.changed.Publish(struct{}{})
	}
	return len(picked)
}

func (v *preview) hasEnded() bool {
	select {
	case <-v.ended:
		return true
	default:
		return false
	}
}

func (v *preview) isIn(dir string) bool {
	return slices.ContainsFunc(v.programs, func(prog *program) bool { return isIn(prog.dir, dir) })
}

func isIn(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

// isOfAnother reports whether a port belongs to something that is not prog. The caller
// holds mu.
func (p *Previews) isOfAnother(prog *program, port int) bool {
	if slices.Contains(p.avoid, port) {
		return true
	}
	for _, v := range p.open {
		for _, other := range v.programs {
			if other != prog && (other.port == port || portOf(other.state.Address) == port) {
				return true
			}
		}
	}
	return false
}

// portOf returns the port of an address, or 0 for none.
func portOf(address string) int {
	u, err := url.Parse(address)
	if err != nil || address == "" {
		return 0
	}
	return portIn(u)
}
