// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"context"
	"errors"
	"fmt"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/release"
)

// shownReleases is how many releases the page has.
const shownReleases = 12

// ErrNoBranch is returned for a repository without a commit on the branch that
// releases are made from.
var ErrNoBranch = errors.New("the branch has no commit")

// A Remote is where a repository lives on a host.
type Remote struct {
	Repo github.Repo
	URL  string // of its page
}

// Read returns what git and the host know about the repository in folder now.
// remote is nil when it is on no host that can be asked; an answer of the host may
// be as old as age, and pulls are the pull requests that are wanted whatever
// became of them.
//
// A host can be ahead of git here, for example after somebody else has pushed.
// The commits are fetched then, so that what the host says about them can be shown.
func (s *States) Read(ctx context.Context, folder string, remote *Remote, pulls []string, age time.Duration) (Source, error) {
	source, err := s.readNow(ctx, folder, remote, pulls, age)
	if err == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.read[folder] = source
	}
	return source, err
}

// Last returns what Read has returned for folder last, and asks neither git nor the host. ok is
// false when it was never read.
func (s *States) Last(folder string) (source Source, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	source, ok = s.read[folder]
	return source, ok
}

func (s *States) readNow(ctx context.Context, folder string, remote *Remote, pulls []string, age time.Duration) (Source, error) {
	source := Source{Folder: folder, Branch: BranchOf(ctx, folder)}
	if err := source.readGit(ctx); err != nil {
		return source, err
	}
	if remote == nil {
		return source, nil
	}
	source.OnHost, source.URL = true, remote.URL
	place := Place{Repo: remote.Repo, Branch: source.Branch}
	source.Known = s.Get(ctx, place, source.newestTag(), pulls, age)
	if at := s.place(place); at.isNews(ctx, source) {
		if err := gitremote.Fetch(ctx, folder); err != nil {
			at.fetchAgain(ctx)
			if ctx.Err() == nil {
				logger.Git.WarnContext(ctx, "new commits on the host could not be fetched", "folder", folder, "error", err)
			}
			return source, nil
		}
		if err := source.readGit(ctx); err != nil {
			return source, err
		}
	}
	return source, nil
}

// fetchPause is how long a repository whose host cannot be reached is not fetched again.
const fetchPause = time.Minute

// isNews reports whether the host has a newer commit than the repository of
// source. It says so once for each commit, because a fetch that did not bring it
// would not bring it the next time either.
func (p *place) isNews(ctx context.Context, source Source) bool {
	commits := source.Known.State.Commits
	if len(commits) == 0 || commits[0].Hash == source.Sent || hasCommit(ctx, source.Folder, commits[0].Hash) {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.missed == commits[0].Hash && (p.retry.IsZero() || time.Now().Before(p.retry)) {
		return false
	}
	p.missed, p.retry = commits[0].Hash, time.Time{}
	return true
}

// fetchAgain lets the commit that a failed fetch did not bring be fetched once more: at once when
// it was only stopped because somebody closed the page, and else when the reason may have gone.
func (p *place) fetchAgain(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.retry = time.Now()
	if ctx.Err() == nil {
		p.retry = p.retry.Add(fetchPause)
	}
}

// BranchOf returns the branch that the releases of the repository in folder are
// made from: the main one of the remote, or the present one without a remote.
func BranchOf(ctx context.Context, folder string) string {
	if gitorigin.IsSet(ctx, folder) {
		return gitbranch.OfRemote(ctx, folder)
	}
	branch, err := gitbranch.CheckedOut(ctx, folder)
	if err != nil {
		return "main"
	}
	return branch
}

// readGit reads what git knows. When ctx ends before git has answered, that is the
// error: a question without an answer says nothing about the repository.
func (s *Source) readGit(ctx context.Context) error {
	err := s.askGit(ctx)
	if ended := ctx.Err(); ended != nil {
		return ended
	}
	return err
}

func (s *Source) askGit(ctx context.Context) error {
	at, err := newest(ctx, s.Folder, s.Branch)
	if err != nil {
		return err
	}
	s.Sent = at
	if gitorigin.IsSet(ctx, s.Folder) {
		s.Sent = tip(ctx, s.Folder, "refs/remotes/origin/"+s.Branch)
	}
	s.History, err = release.Read(ctx, s.Folder, at, shownReleases)
	return err
}

// Newest returns the last commit of the branch that the repository in folder makes its
// releases from, here or on the remote as it was fetched last: the one that has the commits
// of both. After the two went apart, what is on the remote counts, because only that can be
// released.
func Newest(ctx context.Context, folder string) (commit string, err error) {
	return newest(ctx, folder, BranchOf(ctx, folder))
}

func newest(ctx context.Context, folder, branch string) (commit string, err error) {
	here, there := tip(ctx, folder, "refs/heads/"+branch), tip(ctx, folder, "refs/remotes/origin/"+branch)
	commit = there
	if here != "" && (there == "" || there == here || isAncestor(ctx, folder, there, here)) {
		commit = here
	}
	if commit == "" {
		return "", fmt.Errorf("%s of %s: %w", branch, folder, ErrNoBranch)
	}
	return commit, nil
}

func (s *Source) newestTag() string {
	if len(s.History.Releases) == 0 {
		return ""
	}
	return s.History.Releases[0].Tag
}

// tip returns the commit that a ref names, or "" when there is no such ref.
func tip(ctx context.Context, folder, ref string) string {
	at, _ := gitref.Tip(ctx, folder, ref) // the caller looks whether its context has ended
	return at
}

func hasCommit(ctx context.Context, folder, hash string) bool {
	return cmdexec.Git(folder, "cat-file", "-e", hash+"^{commit}").WithContext(ctx).Run() == nil
}

func isAncestor(ctx context.Context, folder, older, newer string) bool {
	has, err := gitbranch.Has(ctx, folder, newer, older)
	return has && err == nil // a commit that is not here is in the history of none
}
