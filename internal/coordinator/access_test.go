// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"encoding/json/v2"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/speccomment"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// A plane is a coordinator with computers that say that they can read testRepo.
type plane struct {
	t     *testing.T
	reg   *Registry
	store CommentStore
	svc   *CommentService
}

func newPlane(t *testing.T) *plane {
	reg, store := NewRegistry(), NewMemCommentStore()
	return &plane{t, reg, store, NewCommentService(store, reg)}
}

// A laptop is one computer, with what it has got.
type laptop struct {
	*captureSender
	at   *plane
	inst Instance
}

// connect connects a computer of a person in org_1 that shows these keys, the newest first.
func (p *plane) connect(sub string, keys ...string) *laptop {
	return p.connectTo("org_1", sub, testRepo, keys...)
}

func (p *plane) connectTo(org, sub, repo string, keys ...string) *laptop {
	l := &laptop{captureSender: &captureSender{}, at: p}
	l.inst = p.reg.Join(Instance{Principal: Principal{Sub: sub, OrgID: org}, Conn: l.captureSender, Manifest: showing(org+sub+repo, repo, keys)})
	p.svc.Registered(p.t.Context(), l.inst, Manifest{})
	return l
}

func showing(id, repo string, keys []string) Manifest {
	return NewManifest(id, "v1", []WorkspaceRef{{Remote: repo, Readable: true, CommentKeys: keys}}, []string{"comments"})
}

func (l *laptop) shows(keys ...string) {
	before := l.inst.Manifest
	l.inst.Manifest = showing(l.inst.ID(), before.Workspaces[0].Remote, keys)
	l.at.reg.UpdateManifest(l.inst)
	l.at.svc.Registered(l.at.t.Context(), l.inst, before)
}

func (l *laptop) does(ev speccomment.Event) error {
	return l.at.svc.Apply(l.at.t.Context(), l.inst, ev)
}

// writes begins a thread and returns its ID.
func (l *laptop) writes(text string) string {
	l.at.t.Helper()
	if err := l.does(createEvent("specs/x.md", text, "")); err != nil {
		l.at.t.Fatal(err)
	}
	return l.opsFor(speccomment.OpCreate)[len(l.opsFor(speccomment.OpCreate))-1].Thread.ID
}

// has expects these to be the first comments of the threads that the computer has now.
func (l *laptop) has(when string, want ...string) {
	l.at.t.Helper()
	threads := map[string]string{}
	for _, ev := range l.all() {
		if ev.Op == speccomment.OpSync {
			clear(threads)
		} else {
			ev.Threads = []speccomment.Thread{*ev.Thread}
		}
		for _, t := range ev.Threads {
			threads[t.ID] = t.Comments[0].Body
		}
	}
	if got := slices.Sorted(maps.Values(threads)); !slices.Equal(got, want) {
		l.at.t.Errorf("%s, %s has %q, want %q", when, l.inst.Principal.Sub, got, want)
	}
}

// everything is what can be done with a thread that is there.
func everything(thread string) []speccomment.Event {
	return []speccomment.Event{
		replyTo(thread, "let me in"), onThread(speccomment.OpResolve, thread),
		onThread(speccomment.OpReopen, thread), onThread(speccomment.OpOutdated, thread),
	}
}

func (l *laptop) mayDoNothing(when, thread string) {
	l.at.t.Helper()
	for _, ev := range everything(thread) {
		if err := l.does(ev); !errors.Is(err, errInvalid) || !strings.Contains(err.Error(), "unknown thread") {
			l.at.t.Errorf("%s, %s of %s is answered %v, want as for a thread that does not exist", when, ev.Op, l.inst.Principal.Sub, err)
		}
	}
}

// A program can say that its person can read a repository. It gets nothing by that, also not
// with a key that it has made up.
func TestCommentKeys_AThreadIsForWhoeverShowsItsKey(t *testing.T) {
	p := newPlane(t)
	ada, cy := p.connect("ada", "key"), p.connect("cy", "key")
	eve, mallory, stranger := p.connect("eve"), p.connect("mallory", "made up", ""), p.connectTo("org_2", "zoe", testRepo, "key")
	thread := ada.writes("secret")
	for _, l := range []*laptop{ada, cy} {
		l.has("after a comment", "secret")
	}
	for _, l := range []*laptop{eve, mallory, stranger} {
		l.has("after a comment")
		l.mayDoNothing("without the key", thread)
		l.shows(l.inst.Manifest.Workspaces[0].CommentKeys...)
		l.has("after it says the same again")
	}
	for _, ev := range everything(thread) {
		if err := cy.does(ev); err != nil {
			t.Errorf("who has the key cannot %s: %v", ev.Op, err)
		}
	}
	for _, l := range []*laptop{eve, mallory, stranger} {
		l.has("after others have worked on it")
	}

	// What is kept and what is sent names no key.
	kept, _, err := p.store.GetThread(t.Context(), "org_1", thread)
	if err != nil || kept.Key == "" || strings.Contains(kept.Key, "key") {
		t.Errorf("the thread is kept with %q, %v", kept.Key, err)
	}
	sent, err := json.Marshal(cy.all(), jsonopt.Write)
	if err != nil || strings.Contains(string(sent), kept.Key) {
		t.Errorf("a computer gets %s, %v", sent, err)
	}

	// With the key of a repository, one gets what is about this repository.
	other := p.connectTo("org_1", "eve", publicRepo, "key")
	other.has("with the key of another repository")
	other.mayDoNothing("with the key of another repository", thread)
}

// Whoever shows a key that is not in the repository binds their own threads to it.
func TestCommentKeys_NobodyIsShutOut(t *testing.T) {
	p := newPlane(t)
	mallory := p.connect("mallory", "made up")
	bo := p.connect("bo", "")
	bo.writes("from bo")
	mallory.shows("another one", "made up")
	mallory.writes("from mallory")
	ada := p.connect("ada", "key")
	ada.writes("from ada")
	cy := p.connect("cy", "key")
	cy.has("with the key", "from ada", "from bo")
	bo.has("without one", "from bo")
	mallory.has("with a key that nobody else has", "from bo", "from mallory")
}

// Somebody who may not push writes before there is a key. The first one who may take the
// comment away from others is they themselves.
func TestCommentKeys_TheAuthorBindsWhatHasNone(t *testing.T) {
	p := newPlane(t)
	bo, eve := p.connect("bo"), p.connect("eve")
	thread := bo.writes("from bo")
	ada := p.connect("ada", "key")
	inAnother := p.connectTo("org_2", "bo", testRepo, "key")
	inAnother.has("in another organization")
	p.connectTo("org_1", "bo", publicRepo, "key of the other")
	eve.shows()
	for _, l := range []*laptop{ada, eve, bo} {
		l.has("before its author has shown a key", "from bo")
	}
	if err := eve.does(replyTo(thread, "hello")); err != nil {
		t.Errorf("a thread without a key takes no answer: %v", err)
	}

	bo.shows("key")
	bo.has("after its author has shown a key", "from bo")
	if err := ada.does(replyTo(thread, "hello")); err != nil {
		t.Errorf("who has the key cannot answer: %v", err)
	}
	eve.mayDoNothing("after its author has shown a key", thread)
	eve.shows()
	eve.has("after its author has shown a key")
	if got := eve.opsFor(speccomment.OpReply); len(got) != 1 {
		t.Errorf("without the key, somebody got %d answers, want their own", len(got))
	}
}

// Whoever knows only an earlier key gets what was written under it. The others show all keys
// and have all threads.
func TestCommentKeys_ANewKeyIsForWhatComesAfterIt(t *testing.T) {
	p := newPlane(t)
	ada, former, cy := p.connect("ada", "first"), p.connect("former", "first"), p.connect("cy", "first")
	ada.writes("old")
	ada.shows("second", "first")
	ada.writes("new")
	cy.shows("second", "first")
	for _, l := range []*laptop{ada, cy} {
		l.has("with both keys", "new", "old")
	}
	former.shows("first")
	former.has("with the first key", "old") // so it stays with its key although its author has shown another one
}

// The computers of an organization ask their hosts as soon as there is a new key, and not once
// for each computer that has found it.
func TestCommentKeys_TheOthersHearOfANewOne(t *testing.T) {
	p := newPlane(t)
	bo, elsewhere, stranger := p.connect("bo"), p.connectTo("org_1", "cy", publicRepo), p.connectTo("org_2", "zoe", testRepo)
	ada := p.connect("ada")
	heard := func(when string, l *laptop, want int) {
		t.Helper()
		l.mu.Lock()
		defer l.mu.Unlock()
		if len(l.notices) != want || slices.ContainsFunc(l.notices, func(n teamboard.Notice) bool { return n.Type != teamboard.FrameKeys }) {
			t.Errorf("%s, %s has heard %v, want %d notices", when, l.inst.Principal.Sub, l.notices, want)
		}
		l.notices = nil
	}
	heard("without a key", bo, 0)
	ada.shows("first")
	heard("after the first key", bo, 1)
	heard("after the first key", elsewhere, 1)
	heard("after the first key", stranger, 0)
	ada.shows("first")
	heard("after the same key again", bo, 0)
	bo.shows("first")
	ada.shows("first")
	for _, l := range []*laptop{ada, bo, elsewhere} {
		heard("after another one has found it", l, 0)
	}
	bo.shows("second", "first")
	heard("after the second key", ada, 1)
	heard("after the second key", bo, 0)
}

// A second computer with the ID of the one that shows a new key is another computer.
func TestCommentKeys_ACopyOfTheSettingsHearsOfANewOne(t *testing.T) {
	p := newPlane(t)
	copied, ada := p.connect("ada"), p.connect("ada")
	ada.shows("first")
	if len(copied.notices) != 1 || len(ada.notices) != 0 {
		t.Errorf("the copy has heard %v, and the one with the key %v", copied.notices, ada.notices)
	}
}

// The comments still arrive when they cannot be bound or an instance cannot be told.
func TestCommentKeys_SurviveAFailure(t *testing.T) {
	th := speccomment.Thread{ID: "t1", OrgID: "org_1", WorkspaceID: testRepo, AuthorSub: "ada", Comments: []speccomment.Comment{{Body: "old"}}}
	reg := NewRegistry()
	p := &plane{t, reg, nil, NewCommentService(&scriptedStore{repos: map[string][]speccomment.Thread{testRepo: {th}}, putErr: errStore}, reg)}
	gone := &refusingSender{}
	reg.Join(Instance{Principal: member, Manifest: showing("gone", testRepo, nil), Conn: gone})
	p.connect("ada", "key").has("when the store takes nothing", "old")
	if gone.tried != 1 {
		t.Errorf("an instance was told %d times", gone.tried)
	}
}
