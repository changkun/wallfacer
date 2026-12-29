// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/speccomment"
)

var (
	errShared  = errors.New("the comment is shared")
	errNotTold = errors.New("the server was not told")
)

// sharedComments are the threads on files of a workspace where a team shares those on specs.
// What people say in these is at their server. The folder has the other threads, and of these
// only what [comments.Folder.Follow] keeps.
type sharedComments struct {
	comments.Folder
	relay *CommentRelay
	repos map[string]string // the folders where people share them, by the remote
	// unreadable are the remotes that the person cannot read.
	unreadable []string
	me         string                   // the ID of the person at the server
	keeps      func(folder string) bool // whether nobody else has the specs of a folder
	text       func(comments.Thread) (text string, below int)
	do         func(speccomment.Event, func(speccomment.Thread) bool) (speccomment.Thread, error)
}

func (b *Board) sharedComments(ctx context.Context) sharedComments {
	s := sharedComments{Folder: b.store.Comments(), repos: map[string]string{}, text: b.textOf, keeps: b.keepsSpecs}
	team := b.team()
	if team == nil || !team.SharesComments() {
		return s
	}
	s.relay, s.me = team.Comments, team.Member
	if p := principalFrom(ctx); s.me == "" && p != nil {
		s.me = p.Sub
	}
	for _, folder := range b.Folders() {
		switch repo := coordinator.RepoKey(folder); {
		case repo == "", s.repos[repo] != "": // nobody else has it, or it is there twice
		case team.CannotRead(repo):
			s.unreadable = append(s.unreadable, repo)
		default:
			s.repos[repo] = folder
		}
	}
	s.do = func(ev speccomment.Event, done func(speccomment.Thread) bool) (speccomment.Thread, error) {
		t, err := s.relay.Do(ctx, ev, done)
		if err != nil && !errors.Is(err, ErrCoordinatorUnavailable) && !errors.Is(err, errNotConfirmed) {
			err = fmt.Errorf("%w: %w", errNotTold, err)
		}
		return t, err
	}
	return s
}

// Threads returns those that are here and those of the team, as one list.
func (s sharedComments) Threads() ([]comments.Thread, error) {
	kept, err := s.Folder.Threads()
	var all []comments.Thread
	followed := map[string]comments.Thread{}
	for _, t := range kept {
		if t.Shared == "" {
			all = append(all, t)
		} else {
			followed[t.ID] = t
		}
	}
	for repo, folder := range s.repos {
		for _, t := range s.relay.ThreadsForRepo(repo) {
			if t.Status != speccomment.StatusOutdated {
				all = append(all, s.with(followed[t.ID], t, folder))
			}
		}
	}
	slices.SortFunc(all, func(a, b comments.Thread) int { return cmp.Compare(a.ID, b.ID) })
	return all, err
}

// with returns a thread of the team with what is only about this computer.
func (s sharedComments) with(here comments.Thread, t speccomment.Thread, folder string) comments.Thread {
	whole := comments.Thread{
		ID: t.ID, Folder: folder, Path: pathOfSpec(t.SpecPath), Anchor: t.Anchor, Shared: t.WorkspaceID,
		Sent: here.Sent, Chat: here.Chat,
	}
	if t.Resolved {
		whole.Resolved = cmp.Or(t.ResolvedAt, t.CreatedAt)
	}
	for _, c := range t.Comments {
		said := comments.Comment{ID: c.ID, Agent: c.Agent, Person: c.AuthorSub, Text: c.Body, At: c.CreatedAt}
		if c.AuthorSub == s.me {
			said.Person = ""
		}
		if c.Agent {
			said.To = c.ParentID
		}
		whole.Said = append(whole.Said, said)
	}
	for _, c := range here.Said {
		if !s.has(t, c) {
			whole.Said = append(whole.Said, c)
		}
	}
	return whole
}

// has reports whether the server has what an agent of this computer said.
func (sharedComments) has(t speccomment.Thread, said comments.Comment) bool {
	return slices.ContainsFunc(t.Comments, func(c speccomment.Comment) bool { return c.ParentID == said.To && c.Keeps(said.Text) })
}

// pathOfSpec returns the path of a spec in its folder. Earlier versions could leave out the
// first part of it.
func pathOfSpec(path string) string {
	if spec.Is(path) {
		return path
	}
	return "specs/" + path
}

// Begin stores a thread. One on a spec goes to the team, unless the spec is in the app or it is
// about the header: that is not the same for everybody.
func (s sharedComments) Begin(on comments.Thread, text string) (comments.Thread, error) {
	repo := s.repoOf(on.Folder)
	if repo == "" || !spec.Is(on.Path) || s.keeps(on.Folder) {
		return s.Folder.Begin(on, text)
	}
	anchor := s.belowHeader(on, repo)
	if anchor.LineHint < 1 {
		return s.Folder.Begin(on, text)
	}
	before := s.relay.ThreadsForRepo(repo)
	ev := speccomment.Event{Op: speccomment.OpCreate, Repo: repo, Thread: &speccomment.Thread{
		SpecPath: on.Path, Anchor: anchor, Comments: []speccomment.Comment{{Body: strings.TrimSpace(text)}},
	}}
	if err := ev.Thread.CanBegin(); err != nil {
		return comments.Thread{}, err
	}
	made, err := s.do(ev, func(t speccomment.Thread) bool {
		first, _ := t.Root()
		return t.SpecPath == on.Path && first.Body == ev.Thread.Comments[0].Body && t.Anchor.LineHash == anchor.LineHash &&
			!slices.ContainsFunc(before, func(b speccomment.Thread) bool { return b.ID == t.ID })
	})
	return s.with(comments.Thread{}, made, on.Folder), err
}

func (s sharedComments) repoOf(folder string) string {
	for repo, at := range s.repos {
		if at == folder {
			return repo
		}
	}
	return ""
}

// belowHeader returns the anchor of a thread as a team has it. Its lines are counted from the
// first one below the header of the spec, and are less than 1 in the header.
func (s sharedComments) belowHeader(on comments.Thread, repo string) speccomment.Anchor {
	on.Shared = repo
	text, below := s.text(on)
	seen, from := on.Anchor.ExactText, on.Anchor.LineHint-below
	if at := (comments.Lines{From: from, To: from + strings.Count(seen, "\n")}); comments.Says(text, at, seen) {
		return comments.AnchorOf(text, at, true)
	}
	return comments.AnchorOfSeen(seen, from)
}

// bodyOf returns what stands below the header of a spec, and how many lines are above it.
func bodyOf(text, path string) (body string, below int) {
	body, err := spec.BodyForAnchoring([]byte(text), path)
	if err != nil {
		return text, 0 // the page of the spec shows all of it then
	}
	return body, strings.Count(text, "\n") - strings.Count(body, "\n")
}

// ofTeam returns a thread that the team has, and its repository. Without one, it is empty.
func (s sharedComments) ofTeam(id string) (t speccomment.Thread, repo string) {
	for repo := range s.repos {
		threads := s.relay.ThreadsForRepo(repo)
		if i := slices.IndexFunc(threads, func(t speccomment.Thread) bool { return t.ID == id }); i >= 0 {
			return threads[i], repo
		}
	}
	return speccomment.Thread{}, ""
}

// Say adds what the person says. A resolved thread is open again.
func (s sharedComments) Say(thread, text string) (comments.Thread, error) {
	t, repo := s.ofTeam(thread)
	if repo == "" {
		return s.Folder.Say(thread, text)
	}
	c, err := t.Admit(speccomment.Comment{ThreadID: thread, Body: strings.TrimSpace(text)})
	if err != nil {
		return comments.Thread{}, err
	}
	if t.Resolved {
		if _, err := s.Resolve(thread, false); err != nil {
			return comments.Thread{}, err
		}
	}
	return s.say(t, repo, c)
}

func (s sharedComments) say(t speccomment.Thread, repo string, c speccomment.Comment) (comments.Thread, error) {
	t, err := s.do(speccomment.Event{Op: speccomment.OpReply, Repo: repo, Comment: &c}, func(now speccomment.Thread) bool {
		return now.ID == t.ID && slices.ContainsFunc(now.Comments[min(len(t.Comments), len(now.Comments)):], func(said speccomment.Comment) bool {
			return said.ParentID == c.ParentID && said.Keeps(c.Body)
		})
	})
	return s.with(comments.Thread{}, t, s.repos[repo]), err
}

// Resolve says that a thread is done, or that it is not.
func (s sharedComments) Resolve(thread string, done bool) (comments.Thread, error) {
	t, repo := s.ofTeam(thread)
	if repo == "" {
		return s.Folder.Resolve(thread, done)
	}
	op := speccomment.OpReopen
	if done {
		op = speccomment.OpResolve
	}
	t, err := s.do(speccomment.Event{Op: op, Repo: repo, Thread: &speccomment.Thread{ID: t.ID}}, func(now speccomment.Thread) bool {
		return now.ID == thread && now.Resolved == done
	})
	return s.with(comments.Thread{}, t, s.repos[repo]), err
}

// Rewrite gives a comment another text that nobody else has seen.
func (s sharedComments) Rewrite(thread, comment, text string) (comments.Thread, error) {
	if _, repo := s.ofTeam(thread); repo != "" {
		return comments.Thread{}, errShared
	}
	return s.Folder.Rewrite(thread, comment, text)
}

// Remove takes a comment away that nobody else has seen.
func (s sharedComments) Remove(thread, comment string) error {
	if _, repo := s.ofTeam(thread); repo != "" {
		return errShared
	}
	return s.Folder.Remove(thread, comment)
}

// describe says who wrote what the team has, and what of it is missing.
func (s sharedComments) describe(list *commentList) {
	var all []speccomment.Thread
	for repo := range s.repos {
		all = append(all, s.relay.ThreadsForRepo(repo)...)
	}
	if len(all) > 0 {
		list.People = s.relay.Authors(all)
	}
	slices.Sort(s.unreadable)
	list.Unreadable = s.unreadable
}

// answerTeam gives the team what agents answer to its comments, until the board closes. While
// there is no connection it stays on this computer, and goes when the next one brings the
// comments.
func (b *Board) answerTeam() {
	said, stopSaid := b.store.WatchComments()
	id, came := b.teamSaid.SubscribeWake()
	b.watchers.Go(func() {
		defer stopSaid()
		defer b.teamSaid.UnsubscribeWake(id)
		for {
			if err := b.sharedComments(b.open).handOver(); err != nil && b.open.Err() == nil {
				logger.Handler.Info("answers of agents to comments of a team wait on this computer", "workspace", b.id, "error", err)
			}
			select {
			case <-b.open.Done():
				return
			case <-said:
			case <-came:
			}
		}
	})
}

// handOver gives the server what agents of this computer have said and it does not have.
func (s sharedComments) handOver() error {
	followed, err := s.Folder.Threads()
	if err != nil {
		return err
	}
	for _, here := range followed {
		t, repo := s.ofTeam(here.ID)
		if here.Shared == "" || repo == "" {
			continue
		}
		for _, c := range here.Said {
			if c.Text == "" {
				continue // that an agent said nothing is no news for others
			}
			if !s.has(t, c) {
				answer, err := t.Admit(speccomment.Comment{ThreadID: t.ID, ParentID: c.To, Agent: true, Body: c.Text})
				if err != nil { // the person still sees it in the thread, on this computer
					logger.Handler.Warn("a thread of a team has no room for the answer of an agent", "thread", t.ID, "repo", repo, "error", err)
					continue
				}
				if _, err := s.say(t, repo, answer); err != nil {
					return err
				}
			}
			if err := s.Drop(here.ID, c); err != nil {
				return err
			}
		}
	}
	return nil
}
