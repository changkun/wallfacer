// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/automation"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// Releases without a person follow git and no clock of their own, see
// [shipping.Source.DueRelease]. A commit whose release has failed is not tried again.

var (
	failReleaseWhen = newFailure(http.StatusUnprocessableEntity, "release_when_invalid",
		"Choose off, merge, day or week.")
	failReleaseStopped = newFailure(http.StatusInternalServerError, "release_interrupted",
		"Wallfacer was stopped while it made the release. Look at what is there before you try again.")
	failReleaseNotNoted = newFailure(http.StatusInternalServerError, "release_not_noted",
		"The release could not be noted, so it was not made. See the server log.")
)

// releasesAlone returns what the person has chosen about releases without them.
func (b *Board) releasesAlone() shipchoice.Alone { return value(b.alone.Load()) }

// makesReleases reports whether releases are made without a person.
func (b *Board) makesReleases() bool { return b.releasesAlone().IsOn() && b.mayReleaseAlone() }

// mayReleaseAlone reports whether the rules let releases be made without a person.
func (b *Board) mayReleaseAlone() bool {
	given := b.rules.From(b.Folders()...)
	return b.lets("release") && (!given.Rules.OwnersRelease || given.Owner)
}

// setReleases takes what the person has chosen. The same choice again changes nothing, or its
// time would begin anew.
func (b *Board) setReleases(when shipchoice.Rhythm) {
	if b.releasesAlone().When() != when {
		b.alone.Store(&shipchoice.Alone{Rhythm: when, Since: time.Now()})
	}
}

// hasReleases reports whether a repository of the workspace is released by tags and has had a
// release. One on GitHub counts while GitHub says whether its checks pass.
func (b *Board) hasReleases(ctx context.Context) bool {
	ws, connected := b.record(), b.isOnGitHub(ctx)
	return slices.ContainsFunc(b.Folders(), func(folder string) bool {
		if ws.ShippingFor(folder).Release != shipchoice.ReleaseTag || b.remoteOf(folder) != nil && !connected {
			return false
		}
		has, err := release.Any(ctx, folder)
		if err != nil {
			logger.Handler.WarnContext(ctx, "it is not known whether a repository has had a release", "folder", folder, "error", err)
		}
		return has
	})
}

func (b *Board) startReleaseWatcher(ctx context.Context) {
	b.startWatcher(ctx, "release", watcher.Config{Interval: constants.ReleaseInterval, Init: b.makeReleases, Action: b.makeReleases})
}

// makeReleases makes those that are due in the repositories of the workspace.
func (b *Board) makeReleases(ctx context.Context) {
	if !b.makesReleases() || b.breakers["release"].isOpen() {
		return
	}
	ws := b.record()
	var refused *refusal
	for _, source := range b.repositories(ctx, ws) {
		why := b.releaseWhatIsDue(ctx, source, ws.ShippingFor(source.Folder))
		if why != nil && ctx.Err() == nil && !errors.Is(why.cause, github.ErrNotConnected) {
			refused = why
			logger.Handler.WarnContext(ctx, "a release cannot be made now", "folder", source.Folder, "reason", why.failure.Code(), "error", why.cause)
		}
	}
	if refused != nil {
		b.breakers["release"].recordFailure(refused.failure.Message())
		return
	}
	b.breakers["release"].recordSuccess()
}

// releaseWhatIsDue makes the release of one repository when it is due. What it returns is why
// that has to be looked at again later.
func (b *Board) releaseWhatIsDue(ctx context.Context, source shipping.Source, choice shipchoice.Shipping) *refusal {
	if !source.Tags {
		return nil
	}
	if err := source.Known.Err; err != nil {
		return &refusal{failure: githubFailure(err), cause: err}
	}
	last, err := b.book.Attempt(source.Folder)
	if err != nil {
		return &refusal{failure: failReleaseNotNoted, cause: err}
	}
	if commit, _ := b.dueIn(ctx, source, last); commit == "" && !last.IsOpen() {
		return nil
	}
	if !b.releases.begin(source.Folder) {
		return nil
	}
	defer b.releases.end(source.Folder)
	if last.IsOpen() {
		return b.endInterrupted(ctx, source, last)
	}
	return b.releaseNow(ctx, source.Folder, choice, last)
}

// dueIn returns the release that is due in a repository and has not failed before.
func (b *Board) dueIn(ctx context.Context, source shipping.Source, last automation.Attempt) (commit string, draft shipping.ReleaseDraft) {
	if commit, draft = source.DueRelease(b.releasesAlone(), workOf(b.store.ListTasks(ctx, true)), time.Now()); last.HasFailedAt(commit) {
		return "", shipping.ReleaseDraft{}
	}
	return commit, draft
}

// releaseNow makes the release that is due, once it has what others have released a moment ago
// and nothing lands where the command of the repository works.
func (b *Board) releaseNow(ctx context.Context, folder string, choice shipchoice.Shipping, last automation.Attempt) *refusal {
	if gitorigin.IsSet(ctx, folder) {
		if err := gitremote.Fetch(ctx, folder); err != nil {
			return &refusal{failure: failGitFetch, cause: err}
		}
	}
	if choice.Command != "" {
		letLand, err := b.holdLine(ctx, folder, landingLimit)
		if err != nil {
			return &refusal{failure: failReleaseWaits, cause: err}
		}
		defer letLand()
	}
	source := b.shippingOf(ctx, folder, choice)
	commit, draft := b.dueIn(ctx, source, last)
	if commit == "" || choice.Command != "" && !source.IsNewest(commit) { // it works on the newest
		return nil
	}
	try := automation.Attempt{Commit: commit, Version: draft.Version, At: time.Now()}
	if refused := b.letHooks(ctx, folder, commit); refused != nil {
		if last.Held && last.Commit == commit {
			return nil // the person knows
		}
		try.Ended, try.Held, try.Failed = true, true, refused.failure.Message()
		return notNoted(b.book.Try(folder, try))
	}
	if err := b.book.Try(folder, try); err != nil {
		return notNoted(err)
	}
	return b.releaseAlone(ctx, source, choice, release.Order{Dir: folder, Branch: source.Branch, Commit: commit, Tag: draft.Version}, draft.Notes)
}

// notNoted is that the book cannot be written, or nil. Without it a release could be made twice.
func notNoted(err error) *refusal {
	if err == nil {
		return nil
	}
	return &refusal{failure: failReleaseNotNoted, cause: err}
}

// releaseAlone makes a release that is noted as tried, and notes what has become of it.
func (b *Board) releaseAlone(ctx context.Context, source shipping.Source, choice shipchoice.Shipping, order release.Order, notes string) *refusal {
	ctx, cancel := context.WithTimeout(ctx, releaseLimit)
	defer cancel()
	_, refused := b.makeRelease(ctx, order, choice.Command, notes)
	switch {
	case refused == nil:
		return notNoted(b.book.Made(order.Dir))
	case b.open.Err() != nil:
		return nil // the next server sees that it was interrupted
	case refused.failure.Code() == failReleaseFolder.Code():
		// The person works in the folder, so the command was not started.
		return cmp.Or(notNoted(b.book.Forget(order.Dir)), refused)
	case refused.failure.Code() == failReleaseRefused.Code():
		if has, err := b.isReleased(ctx, source, order.Tag); err == nil && has {
			return notNoted(b.book.Forget(order.Dir)) // another computer was a moment faster
		}
	}
	return notNoted(b.book.Fail(order.Dir, refused.failure.Message()))
}

// isReleased reports whether others have a version by now.
func (b *Board) isReleased(ctx context.Context, source shipping.Source, version string) (bool, error) {
	if gitorigin.IsSet(ctx, source.Folder) {
		return gitremote.HasTag(ctx, source.Folder, version)
	}
	return source.HasReleased(version), nil
}

// endInterrupted notes what has become of the release during which the server has stopped.
func (b *Board) endInterrupted(ctx context.Context, source shipping.Source, last automation.Attempt) *refusal {
	has, err := b.isReleased(ctx, source, last.Version)
	switch {
	case err != nil:
		return &refusal{failure: failGitFetch, cause: err}
	case has:
		return notNoted(b.book.Made(source.Folder))
	}
	return notNoted(b.book.Fail(source.Folder, failReleaseStopped.Message()))
}

// releasedAlone returns which versions of a repository were made without a person, and the last
// such release when it was not made.
func (b *Board) releasedAlone(folder string) (made []string, failed *shipping.FailedRelease, err error) {
	last, err := b.book.Attempt(folder)
	if err != nil {
		return nil, nil, err
	}
	if last.Failed != "" {
		failed = &shipping.FailedRelease{Commit: last.Commit, Version: last.Version, At: last.At, Reason: last.Failed}
	}
	made, err = b.book.Released(folder)
	return made, failed, err
}

// failedReleases returns the releases without a person that were not made. The same reason at
// the next commit is no news.
func (b *Board) failedReleases() map[string]*need {
	needs := map[string]*need{}
	for _, folder := range b.Folders() {
		_, failed, err := b.releasedAlone(folder)
		if err != nil {
			logger.Handler.Warn("it is not known whether a release has failed", "folder", folder, "error", err)
			continue
		}
		if failed != nil && time.Since(failed.At) < releaseIsNews {
			needs["release "+folder+" "+failed.Reason] = &need{
				about: failed.Version + " of " + filepath.Base(folder) + " was not released",
				stop:  stop{why: strings.TrimSuffix(failed.Reason, ".")}, from: failed.At, path: pathOfShipping,
			}
		}
	}
	return needs
}
