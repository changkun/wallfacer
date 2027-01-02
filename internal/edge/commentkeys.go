// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"time"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/coordinator/client"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/speccomment"
)

const (
	// keyAgainAfter is how long a host is offered no other key once it did not take one:
	// mostly the person may not push there, and each try can need a touch of their key.
	keyAgainAfter = 24 * time.Hour
	// firstKeyWithin is how long a comment waits for its repository to have a key.
	firstKeyWithin = 20 * time.Second
)

// takesKeys reports whether a new key can be offered to the host.
func (r hostAnswer) takesKeys() bool { return time.Since(r.keyRefused) >= keyAgainAfter }

// commentKeys returns the keys for the comments on a repository, of which the host has
// just named the present one. The commits behind it are read only when it is another one
// than before.
func (r *readable) commentKeys(ctx context.Context, repo, folder, present string) boardkey.Comments {
	last := r.last(repo).comments
	switch present {
	case last.Present():
		return last
	case "":
		return boardkey.Comments{}
	}
	all, err := boardkey.ReadComments(ctx, r.code.Repository(folder), present)
	if err != nil {
		logger.Main.WarnContext(ctx, "comments on the specs of a repository can be missing until its host is asked again", "repository", repo, "error", err)
		return last
	}
	return all
}

// makeKey gives the comments on a repository a new key in place of the last one, or of none.
// When the host does not take it, which it does not from somebody who may not push, the last
// one goes on to be used.
func (r *readable) makeKey(ctx context.Context, repo string, folders []string) {
	last := r.last(repo).comments.Present()
	for _, folder := range folders {
		made, err := boardkey.RenewComments(ctx, r.code.Repository(folder), last)
		if err == nil {
			r.change(repo, func(said *hostAnswer) { said.comments = made })
			return
		}
		if refused, ok := errors.AsType[*place.Refused](err); ok && refused.Moved {
			r.askAbout(ctx, repo, folders) // another computer has made one since
			return
		}
		logger.Main.InfoContext(ctx, "a host takes no key for comments from this computer", "repository", repo, "error", err)
	}
	r.change(repo, func(said *hostAnswer) { said.keyRefused = time.Now() })
}

// makeFirstKey gives a repository a key when somebody is about to comment there and it has
// none. Without one, the comment is there for whoever says that they can read the repository.
func (r *readable) makeFirstKey(ctx context.Context, repo string) {
	if said := r.last(repo); said.comments.Present() != "" || !said.takesKeys() {
		return
	}
	folders, err := r.folders()
	if err != nil {
		logger.Main.WarnContext(ctx, "a comment goes without a key", "repository", repo, "error", err)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, firstKeyWithin)
	defer cancel()
	r.makeKey(ctx, repo, folders[repo])
}

// commentSender returns what sends what a person does with the comments on specs.
func commentSender(ctx context.Context, reads *readable, connector *client.Connector) func(speccomment.Event) error {
	return func(ev speccomment.Event) error {
		if !connector.Connected() || !reads.has(ev.Repo) {
			return core.ErrCoordinatorUnavailable // the coordinator would drop it without a word
		}
		if ev.Op == speccomment.OpCreate || ev.Op == speccomment.OpReply {
			reads.makeFirstKey(ctx, ev.Repo)
			if reads.isNews() {
				connector.Announce() // before the comment, which is bound to what was shown until then
			}
		}
		// While there is no connection the person is told to try again, and not that the server
		// is at fault.
		err := connector.Send(ev)
		if errors.Is(err, client.ErrNotConnected) {
			return core.ErrCoordinatorUnavailable
		}
		return err
	}
}
