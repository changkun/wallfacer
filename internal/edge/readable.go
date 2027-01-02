// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/workspace"
)

const (
	// askEvery is how often the hosts are asked whether the person can still read. Some keys
	// have to be touched for each question, so it is not more often.
	askEvery = time.Hour
	// yesCounts is how long the answer does. One question can go without an answer, such as
	// while the host is down.
	yesCounts = askEvery + askEvery/2
	// askedAtOnce is how many repositories are asked about at the same time.
	askedAtOnce = 4
)

// readable knows which repositories of the workspaces the person can read at their hosts.
// Others show the person what is about these repositories and nothing else, so an address in
// a folder is not enough: anybody can write one there. The workspaces that are not open count
// as well, because the person can look at the server without having one open here.
type readable struct {
	code       place.Place // where the folders are
	workspaces func() ([]workspace.Workspace, error)
	// ask asks the host of the repository in a folder for the keys in it, see boardkey.Find.
	ask func(ctx context.Context, folder string) (boardkey.Keys, error)

	mu    sync.Mutex
	asked map[string]hostAnswer      // by coordinator.RepoKey
	said  []coordinator.WorkspaceRef // what the server was told last
}

// newReadable returns what knows of no repository yet, in the workspaces whose folders are at a place.
func newReadable(code place.Place, workspaces func() ([]workspace.Workspace, error)) *readable {
	return &readable{code: code, workspaces: workspaces, ask: func(ctx context.Context, folder string) (boardkey.Keys, error) {
		return boardkey.Find(ctx, code.Repository(folder))
	}}
}

// A hostAnswer is what a host has said about a repository.
type hostAnswer struct {
	yes  time.Time         // when it said last that the person can read it, or zero
	keys map[string]string // of the boards, by their IDs
	// comments are the keys for the comments on specs.
	comments   boardkey.Comments
	keyRefused time.Time // when the host last did not take a key for comments, or zero
}

func (r hostAnswer) counts() bool { return time.Since(r.yes) < yesCounts }

// announcer is the connection to the server.
type announcer interface {
	Connected() bool
	Announce()                                     // sends the manifest
	Show(ctx context.Context, all teamboard.Found) // shows the keys
}

// follow asks the hosts and tells the server what has changed, until ctx ends. It does so
// while there is a connection: begun tells of each new one, shared of new keys somewhere, and
// changes of the workspaces.
func (r *readable) follow(ctx context.Context, server announcer, begun, shared, changes <-chan struct{}) {
	tick := time.NewTicker(askEvery)
	defer tick.Stop()
	var shown teamboard.Found
	for {
		again, changed := false, false
		select {
		case <-ctx.Done():
			return
		case <-begun:
		case <-changes:
			changed = true
		case <-shared:
			again = true
		case <-tick.C:
			again = true
		}
		if !server.Connected() {
			continue
		}
		r.look(ctx, again)
		if r.isNews() {
			server.Announce()
		}
		// What was shown counts for a time only, so it is shown again although it is the same.
		if found := r.found(); !changed || !reflect.DeepEqual(found, shown) {
			server.Show(ctx, found)
			shown = found
		}
	}
}

// look asks about the repositories without an answer that counts, and with again about all.
// Where a key for comments has been used for long enough, it makes another one.
func (r *readable) look(ctx context.Context, again bool) {
	folders, err := r.folders()
	if err != nil {
		logger.Main.WarnContext(ctx, "which repositories the person can read is not up to date", "error", err)
		return
	}
	r.mu.Lock()
	maps.DeleteFunc(r.asked, func(repo string, _ hostAnswer) bool { return folders[repo] == nil })
	r.mu.Unlock()
	var questions errgroup.Group
	questions.SetLimit(askedAtOnce)
	for repo, in := range folders {
		if again || !r.has(repo) {
			questions.Go(func() error {
				r.askAbout(ctx, repo, in)
				if said := r.last(repo); said.counts() && said.comments.Due() && said.takesKeys() {
					r.makeKey(ctx, repo, in)
				}
				return nil
			})
		}
	}
	_ = questions.Wait() // none fails: a host that does not say yes says no
}

// folders returns the folders of the workspaces by the repository that they are checked out
// from. A folder that has no address at a host is left out.
func (r *readable) folders() (map[string][]string, error) {
	list, err := r.workspaces()
	if err != nil {
		return nil, err
	}
	folders := map[string][]string{}
	seen := map[string]bool{}
	for _, w := range list {
		for _, folder := range w.Folders {
			if seen[folder] {
				continue
			}
			seen[folder] = true
			if repo := coordinator.RepoKey(r.code.Repository(folder)); repo != "" {
				folders[repo] = append(folders[repo], folder)
			}
		}
	}
	return folders, nil
}

// askAbout asks the host of a repository. The folders can have different ways to it, such as
// one with a key and one with a password, and one that works is enough.
func (r *readable) askAbout(ctx context.Context, repo string, folders []string) {
	before := r.last(repo).comments.Present()
	var said hostAnswer
	for _, folder := range folders {
		found, err := r.ask(ctx, folder)
		if err == nil {
			// By the clock on the wall, because the other one stands still while the computer sleeps.
			said = hostAnswer{yes: time.Now().Round(0), keys: found.Boards, comments: r.commentKeys(ctx, repo, folder, found.Comments)}
			break
		}
		logger.Main.InfoContext(ctx, "a host does not let the person read a repository", "repository", repo, "error", err)
	}
	if ctx.Err() != nil {
		return
	}
	r.change(repo, func(last *hostAnswer) {
		if said.yes.IsZero() {
			return // the last answer counts for a while
		}
		if last.comments.Present() != before {
			said.comments = last.comments // a key that was made here since the question
		}
		said.keyRefused = last.keyRefused
		*last = said
	})
}

// last returns what is known of a repository.
func (r *readable) last(repo string) hostAnswer {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.asked[repo]
}

func (r *readable) change(repo string, how func(*hostAnswer)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.asked == nil {
		r.asked = map[string]hostAnswer{}
	}
	said := r.asked[repo]
	how(&said)
	r.asked[repo] = said
}

// has reports whether the person can read a repository.
func (r *readable) has(repo string) bool { return r.last(repo).counts() }

// refused reports whether the host was asked about a repository and did not say yes.
func (r *readable) refused(repo string) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	said, asked := r.asked[repo]
	return asked && !said.counts()
}

// found returns the keys in the repositories that the person can read, and the
// repositories whose hosts do not say yes.
func (r *readable) found() teamboard.Found {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := teamboard.Found{Keys: map[string]map[string]string{}, Refused: []string{}}
	for repo, said := range r.asked {
		if !said.counts() {
			all.Refused = append(all.Refused, repo)
		} else if len(said.keys) > 0 {
			all.Keys[repo] = said.keys
		}
	}
	slices.Sort(all.Refused)
	return all
}

// refs returns the repositories that the person can read, with the keys for their comments.
// The lock is held.
func (r *readable) refs() []coordinator.WorkspaceRef {
	var refs []coordinator.WorkspaceRef
	for _, repo := range slices.Sorted(maps.Keys(r.asked)) {
		if said := r.asked[repo]; said.counts() {
			refs = append(refs, coordinator.WorkspaceRef{Remote: repo, Readable: true, CommentKeys: said.comments.Keys})
		}
	}
	return refs
}

// isNews reports whether the server was told something else last.
func (r *readable) isNews() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !reflect.DeepEqual(r.said, r.refs())
}

// manifest returns what builds the registration of this instance. It names the repositories
// that the person can read with the keys in them, and neither a folder nor any other
// repository.
func (r *readable) manifest(instanceID, version string) func() coordinator.Manifest {
	return func() coordinator.Manifest {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.said = r.refs()
		return coordinator.NewManifest(instanceID, version, r.said, []string{"comments"})
	}
}
