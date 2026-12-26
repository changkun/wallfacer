// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"context"
	"errors"
	"fmt"
	"time"

	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/release"
)

// shownReleases is how many releases the page has.
const shownReleases = 5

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
	source := Source{Folder: folder, Branch: BranchOf(folder)}
	if err := source.readGit(ctx); err != nil {
		return source, err
	}
	if remote == nil {
		return source, nil
	}
	source.OnHost, source.URL = true, remote.URL
	place := Place{Repo: remote.Repo, Branch: source.Branch}
	source.Known = s.Get(ctx, place, source.newestTag(), pulls, age)
	if s.place(place).isNews(ctx, folder, source.Known.State.Commits) {
		if err := gitremote.Fetch(ctx, folder); err != nil {
			logger.Git.WarnContext(ctx, "new commits on the host could not be fetched", "folder", folder, "error", err)
			return source, nil
		}
		if err := source.readGit(ctx); err != nil {
			return source, err
		}
	}
	return source, nil
}

// isNews reports whether the host has a newer commit than the repository in
// folder. It says so once for each commit, because a fetch that did not bring it
// would not bring it the next time either.
func (p *place) isNews(ctx context.Context, folder string, commits []github.Commit) bool {
	if len(commits) == 0 || hasCommit(ctx, folder, commits[0].Hash) {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.missed == commits[0].Hash {
		return false
	}
	p.missed = commits[0].Hash
	return true
}

// BranchOf returns the branch that the releases of the repository in folder are
// made from: the main one of the remote, or the present one without a remote.
func BranchOf(folder string) string {
	if gitutil.HasOriginRemote(folder) {
		return gitutil.RemoteDefaultBranch(folder)
	}
	branch, err := gitutil.DefaultBranch(folder)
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
	here := tip(ctx, s.Folder, "refs/heads/"+s.Branch)
	there := tip(ctx, s.Folder, "refs/remotes/origin/"+s.Branch)
	// The one that has the commits of both. After the two went apart, what is on
	// the remote counts: only that can be released.
	ref := there
	if here != "" && (there == "" || isAncestor(ctx, s.Folder, there, here)) {
		ref = here
	}
	if ref == "" {
		return fmt.Errorf("%s of %s: %w", s.Branch, s.Folder, ErrNoBranch)
	}
	s.Sent = there
	if there == "" && !gitutil.HasOriginRemote(s.Folder) {
		s.Sent = here
	}
	var err error
	s.History, err = release.Read(ctx, s.Folder, ref, shownReleases)
	return err
}

func (s *Source) newestTag() string {
	if len(s.History.Releases) == 0 {
		return ""
	}
	return s.History.Releases[0].Tag
}

// tip returns the commit that a ref names, or "" when there is no such ref.
func tip(ctx context.Context, folder, ref string) string {
	out, err := cmdexec.Git(folder, "rev-parse", "--verify", "--quiet", ref+"^{commit}").WithContext(ctx).Output()
	if err != nil {
		return ""
	}
	return out
}

func hasCommit(ctx context.Context, folder, hash string) bool {
	return cmdexec.Git(folder, "cat-file", "-e", hash+"^{commit}").WithContext(ctx).Run() == nil
}

func isAncestor(ctx context.Context, folder, older, newer string) bool {
	return cmdexec.Git(folder, "merge-base", "--is-ancestor", older, newer).WithContext(ctx).Run() == nil
}
