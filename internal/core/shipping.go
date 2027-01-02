// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"cmp"
	"context"
	"errors"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

const (
	// shippingAge is how old an answer of the host may be on the page, which asks
	// every 30 seconds.
	shippingAge = 20 * time.Second
	// releaseLimit ends a release command. It has time to build and to sign.
	releaseLimit = 30 * time.Minute
	// landingLimit is how long a release command waits for work that lands.
	landingLimit = 10 * time.Minute
	// ReadAtOnce bounds the git commands that one page starts.
	ReadAtOnce = 4
)

var (
	failReleaseNotByTag = failure.New(failure.Conflict, "release_not_by_tag",
		"This repository is not released by version tags. Choose that in the settings of the workspace, under Shipping.")
	failReleaseVersion = failure.New(failure.Unprocessable, "release_version_invalid",
		"This cannot be the name of a version. Use letters, digits, dots and dashes, such as v1.0.0.")
	failReleaseExists = failure.New(failure.Conflict, "release_exists",
		"This version exists already. Choose another one.")
	failReleaseCommit = failure.New(failure.Conflict, "release_commit_not_on_branch",
		"This commit is not on the branch any more. Close this window and choose again.")
	failReleaseNotSent = failure.New(failure.Conflict, "release_commit_not_pushed",
		"The remote repository does not have this commit yet. Push the branch first.")
	failReleaseChecks = failure.New(failure.Conflict, "release_checks_failed",
		"The checks of this commit failed, so it is not released.")
	failReleaseFolder = failure.New(failure.Conflict, "release_folder_not_ready",
		"The command works in the folder of the repository. The folder has to be on this commit, without uncommitted changes.")
	failReleaseRunning = failure.New(failure.Conflict, "release_in_progress",
		"A release of this repository is being made. Wait until it is finished.")
	failReleaseWaits = failure.New(failure.Conflict, "release_waits_for_landing",
		"A merge into this repository has been running for a long time, so nothing was released. Try again when it is finished.")
	failReleaseRefused = failure.New(failure.Conflict, "release_tag_refused",
		"The remote repository did not take the tag, so nothing was released.")
	failReleaseNoTag = failure.New(failure.Conflict, "release_command_without_tag",
		"The command ended without making the tag, so nothing was released.")
	failReleaseTagHere = failure.New(failure.Conflict, "release_tag_not_pushed",
		"The command made the tag and did not push it. Push it yourself, or delete it and try again.")
	failReleaseCommand = failure.New(failure.Conflict, "release_command_failed",
		"The command for the release failed. Look at what it did before you try again.")
	failRelease = failure.New(failure.Fault, "release_failed",
		"The release could not be made. See the server log.")
)

// organizationAnswers is how long a person waits for a server that does not answer. The
// proposals of the repositories come after it.
const organizationAnswers = 3 * time.Second

// ProposalOfOrganization asks the server how the organization ships that the workspace is
// shared with, and reports whether the workspace does otherwise.
func (b *Board) ProposalOfOrganization(ctx context.Context, ws workspace.Workspace) (shipping.Proposal, bool) {
	team := b.TeamByID(ws.Organization)
	if team == nil || !ws.Shown && ws.TeamBoard == nil {
		return shipping.Proposal{}, false
	}
	within, cancel := context.WithTimeout(ctx, organizationAnswers)
	defer cancel()
	way, said, err := team.Shipping(within)
	if err != nil && ctx.Err() == nil {
		logger.Core.WarnContext(ctx, "how the organization ships cannot be read", "error", err)
	}
	if err != nil || !said {
		return shipping.Proposal{}, false
	}
	return shipping.ProposeOfOrganization(ws.ShippingFor(""), ws.Hooks[hooks.Landing], way)
}

// Repositories reads those folders of the workspace that have a commit.
func (b *Board) Repositories(ctx context.Context, ws workspace.Workspace) []shipping.Source {
	folders := slices.DeleteFunc(b.Folders(), func(folder string) bool { return !b.place.Repository(folder).HasCommit() })
	sources := make([]shipping.Source, len(folders))
	var reads errgroup.Group
	reads.SetLimit(ReadAtOnce)
	for i, name := range RepositoryNames(folders) {
		reads.Go(func() error {
			sources[i] = b.ShippingOf(ctx, folders[i], ws.ShippingFor(folders[i]))
			sources[i].Name = name
			return nil
		})
	}
	_ = reads.Wait() // a repository that cannot be read says so on the page
	return sources
}

// ShippingOf reads one repository of the workspace.
func (b *Board) ShippingOf(ctx context.Context, folder string, choice shipchoice.Shipping) shipping.Source {
	source, err := b.shipped.Read(ctx, folder, b.RemoteOf(folder), pullsIn(b.Store.ListTasks(ctx, false), folder), shippingAge)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			logger.Core.WarnContext(ctx, "the state of a repository cannot be read", "folder", folder, "error", err)
		}
		source.Unread = true
	}
	return b.asChosen(ctx, source, choice)
}

// asChosen returns a repository with how it is released, and what became of the releases that
// were to be made without a person.
func (b *Board) asChosen(ctx context.Context, source shipping.Source, choice shipchoice.Shipping) shipping.Source {
	folder := source.Folder
	source.Tags, source.Command = choice.Release == shipchoice.ReleaseTag, choice.Command
	source.Releasing, source.ByOwners = b.releases.running(folder), b.releasedBy(folder, choice)
	var err error
	if source.Automatic, source.Failed, err = b.releasedAlone(folder); err != nil {
		logger.Core.WarnContext(ctx, "it is not known which releases were made without a person", "folder", folder, "error", err)
	}
	return source
}

// RemoteOf returns where the repository in folder lives, or nil when it is on no
// host that can be asked.
func (a *App) RemoteOf(folder string) *shipping.Remote {
	if a.github == nil {
		return nil
	}
	repo, ok := a.repoOnGitHub(folder)
	if !ok {
		return nil
	}
	return &shipping.Remote{Repo: repo, URL: a.github.Page(repo)}
}

// BranchOnHost returns where the repository in folder lives, with the branch that its releases are
// made from. It is false for one that is on no host that can be asked.
func (a *App) BranchOnHost(ctx context.Context, folder string) (shipping.Place, bool) {
	remote := a.RemoteOf(folder)
	if remote == nil {
		return shipping.Place{}, false
	}
	return shipping.Place{Repo: remote.Repo, Branch: a.place.Repository(folder).Main(ctx)}, true
}

// WorkOfTasks returns what the tasks did in each repository.
func WorkOfTasks(tasks []store.Task) []shipping.Work {
	var work []shipping.Work
	for _, t := range tasks {
		if t.IsRoutine() {
			continue
		}
		name := shipping.TaskName{ID: t.ID, Title: t.Label(), Project: t.Project}
		for folder := range t.WorktreePaths {
			if t.CommitHashes[folder] == "" {
				work = append(work, workIn(t, name, folder))
			}
		}
		for folder := range t.CommitHashes {
			work = append(work, workIn(t, name, folder))
		}
		if len(t.WorktreePaths)+len(t.CommitHashes) == 0 {
			work = append(work, workIn(t, name, ""))
		}
		work = append(work, landedBefore(t, name)...)
	}
	return work
}

// landedBefore returns the work of a task that had landed before it went on, the
// newest first.
func landedBefore(t store.Task, name shipping.TaskName) (work []shipping.Work) {
	for _, m := range slices.Backward(t.Landings()) {
		for folder, commit := range m.Commits {
			if commit != t.CommitHashes[folder] {
				work = append(work, shipping.Work{Task: name, Folder: folder, Base: m.Bases[folder], Tip: commit, PullID: m.Pulls[folder].ID})
			}
		}
	}
	return work
}

func workIn(t store.Task, name shipping.TaskName, folder string) shipping.Work {
	w := shipping.Work{
		Task: name, Folder: folder, Branch: t.BranchName, PullID: t.Pulls[folder].ID,
		Base: t.BaseCommitHashes[folder], Tip: t.CommitHashes[folder],
		Told: t.Told, Dropped: t.Status == store.TaskStatusCancelled, Waits: t.WaitsForHost(),
		Open: !t.Status.IsFinished(), Made: t.CreatedAt, About: t.About,
	}
	if t.Landing != nil {
		w.Place, w.Step = t.Landing.In[folder].Place, t.Landing.Step
	}
	return w
}

// RepositoryNames gives each folder a name of its own: its last element, with as
// many of those before it as it takes to tell it from the others.
func RepositoryNames(folders []string) []string {
	names := make([]string, len(folders))
	for i, folder := range folders {
		parts := strings.Split(strings.Trim(filepath.ToSlash(folder), "/"), "/")
		for n := 1; n <= len(parts); n++ {
			names[i] = path.Join(parts[len(parts)-n:]...)
			same := func(other string) bool {
				return other != folder && strings.HasSuffix("/"+strings.Trim(filepath.ToSlash(other), "/"), "/"+names[i])
			}
			if !slices.ContainsFunc(folders, same) {
				break
			}
		}
	}
	return names
}

// A releases knows which repositories a release is being made in.
type releases struct {
	mu sync.Mutex
	in map[string]bool // by folder
}

// begin reports false when one is being made in folder already.
func (l *releases) begin(folder string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.in[folder] {
		return false
	}
	if l.in == nil {
		l.in = map[string]bool{}
	}
	l.in[folder] = true
	return true
}

func (l *releases) running(folder string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.in[folder]
}

func (l *releases) end(folder string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.in, folder)
}

// Release makes the release that a person asks for, unless a rule or a hook is against it. It
// goes on when ctx ends: a release that is half made is worse than one that nobody waits for.
func (b *Board) Release(ctx context.Context, req *shipping.ReleaseRequest) (shipping.ReleaseResult, *Refusal) {
	choice := b.Record().ShippingFor(req.Folder)
	if choice.Release != shipchoice.ReleaseTag {
		return shipping.ReleaseResult{}, &Refusal{Failure: failReleaseNotByTag}
	}
	exception, refused := b.mayRelease(req, choice)
	if refused != nil {
		return shipping.ReleaseResult{}, refused
	}
	if refused := b.letHooks(ctx, req.Folder, req.Commit); refused != nil {
		return shipping.ReleaseResult{}, refused
	}
	if !b.releases.begin(req.Folder) {
		return shipping.ReleaseResult{}, &Refusal{Failure: failReleaseRunning}
	}
	defer b.releases.end(req.Folder)

	ctx = context.WithoutCancel(ctx)
	if choice.Command != "" {
		// It works in the folder, and pushes the branch as a landing does.
		letLand, err := b.HoldLine(ctx, req.Folder, landingLimit)
		if err != nil {
			return shipping.ReleaseResult{}, &Refusal{Failure: failReleaseWaits, Cause: err}
		}
		defer letLand()
	}
	ctx, cancel := context.WithTimeout(ctx, releaseLimit)
	defer cancel()
	order := release.Order{Dir: req.Folder, Branch: b.place.Repository(req.Folder).Main(ctx), Commit: req.Commit, Tag: req.Version}
	if b.checksFailed(ctx, order) {
		return shipping.ReleaseResult{}, &Refusal{Failure: failReleaseChecks}
	}
	result, refused := b.makeRelease(ctx, order, choice.Command, strings.TrimSpace(req.Notes+exception))
	if refused != nil {
		return shipping.ReleaseResult{}, refused
	}
	if err := b.book.Forget(req.Folder); err != nil {
		logger.Core.WarnContext(ctx, "a release that was not made stays on the page although there is one now", "folder", req.Folder, "error", err)
	}
	return result, nil
}

// letHooks refuses a release while the person has not allowed the hooks that come after it.
// Any other error is one of the commit, which the release itself finds.
func (b *Board) letHooks(ctx context.Context, folder, commit string) *Refusal {
	if err := b.Runner.MayRelease(ctx, b.key, folder, commit); HeldByHooks(err) {
		b.releaseHeld.Store(&heldRelease{folder, commit})
		return &Refusal{Failure: FailHooksToAllow, Cause: err}
	}
	return nil
}

// makeRelease makes a release, with a tag that has the notes or with the command of the
// repository, and has begin the hooks that come after it. The caller has begun it in
// releases. Hooks that do not begin are a problem in the result, because the release is made.
func (b *Board) makeRelease(ctx context.Context, order release.Order, command, notes string) (shipping.ReleaseResult, *Refusal) {
	var output string
	var err error
	if command != "" {
		output, err = release.Command(ctx, b.place, order, command)
	} else {
		err = release.Tag(ctx, b.place, order, notes)
	}
	logger.Core.InfoContext(ctx, "release", "folder", order.Dir, "tag", order.Tag, "commit", order.Commit, "error", err)
	if remote := b.RemoteOf(order.Dir); remote != nil {
		b.HostChanged(shipping.Place{Repo: remote.Repo, Branch: order.Branch})
	}
	if err != nil {
		return shipping.ReleaseResult{}, notReleased(err, output)
	}
	b.released.Store(new(time.Now()))
	b.SettingsChanged() // after the first one, others can be made without a person
	result := shipping.ReleaseResult{Tag: order.Tag, Output: output}
	if err := b.Runner.Released(context.WithoutCancel(ctx), b.key, order.Dir, order.Tag); err != nil {
		logger.Core.ErrorContext(ctx, "the hooks after a release do not begin", "folder", order.Dir, "tag", order.Tag, "error", err)
		result.Problem = "The hooks for after a release did not all start."
	}
	return result, nil
}

// releasedBy returns whether a rule leaves releases to the owners of the organization, and
// this person is none. A command writes its own tag, so there is no place for a reason.
func (b *Board) releasedBy(folder string, choice shipchoice.Shipping) shipping.OwnersOnly {
	given := b.rules.From(folder)
	switch {
	case !given.Rules.OwnersRelease || given.Owner:
		return ""
	case choice.Command == "" && given.Rules.Allows(rules.RuleRelease):
		return shipping.WithReason
	}
	return shipping.Never
}

// mayRelease returns why a rule is against a release, or what the tag says when the person
// has made an exception.
func (b *Board) mayRelease(req *shipping.ReleaseRequest, choice shipchoice.Shipping) (inTag string, refused *Refusal) {
	by := b.releasedBy(req.Folder, choice)
	switch {
	case by == "":
		return "", nil
	case by == shipping.Never || strings.TrimSpace(req.Reason) == "":
		return "", b.AgainstRule(failRuleRelease, rules.RuleRelease, by == shipping.WithReason, req.Folder)
	}
	exception, err := b.rules.Of(req.Folder).ExceptionFor(rules.Excuse{Rule: rules.RuleRelease, Reason: req.Reason})
	if err != nil {
		return "", &Refusal{Failure: failRuleReason, Cause: err}
	}
	return "\n\nException: " + exception.String(), nil
}

// HoldLine waits for the work that lands in a repository, and lets no more of it
// land until release is called. It gives up after a while.
func (b *Board) HoldLine(ctx context.Context, folder string, limit time.Duration) (release func(), err error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	return b.Runner.HoldRepository(ctx, folder)
}

// checksFailed reports whether the host knows that the commit to release failed.
// What the host does not say is no reason to refuse: the person was told.
func (b *Board) checksFailed(ctx context.Context, order release.Order) bool {
	source, err := b.shipped.Read(ctx, order.Dir, b.RemoteOf(order.Dir), nil, shippingAge)
	return err == nil && slices.ContainsFunc(source.Known.State.Commits, func(c github.Commit) bool {
		return c.Hash == order.Commit && c.Checks.State == github.CheckFailed
	})
}

// notReleased says why a release was not made. The output of the command, or the answer of the
// remote, goes along.
func notReleased(err error, output string) *Refusal {
	for known, f := range map[error]failure.Failure{
		release.ErrTagForm:     failReleaseVersion,
		release.ErrTagExists:   failReleaseExists,
		release.ErrNotOnBranch: failReleaseCommit,
		release.ErrNotPushed:   failReleaseNotSent,
		release.ErrNotReady:    failReleaseFolder,
	} {
		if errors.Is(err, known) {
			return &Refusal{Failure: f}
		}
	}
	said := func(f failure.Failure, output string) *Refusal {
		return &Refusal{Failure: f, Cause: err, Details: map[string]any{"output": strings.TrimSpace(output)}}
	}
	remote, isRefused := errors.AsType[*place.Refused](err)
	switch {
	case isRefused:
		return said(failReleaseRefused, remote.Output)
	case errors.Is(err, release.ErrNoTag):
		return said(failReleaseNoTag, output)
	case errors.Is(err, release.ErrTagNotSent):
		return said(failReleaseTagHere, output)
	case errors.Is(err, release.ErrCommand):
		return said(failReleaseCommand, cmp.Or(output, err.Error()))
	}
	return &Refusal{Failure: failRelease, Cause: err}
}
