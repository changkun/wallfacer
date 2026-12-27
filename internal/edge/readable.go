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
	workspaces func(*workspace.Principal) ([]workspace.Workspace, error)
	// ask asks the host of the repository in a folder for the keys in it. It is boardkey.Find.
	ask func(ctx context.Context, folder string) (boardkey.Keys, error)

	mu    sync.Mutex
	asked map[string]reply // by coordinator.RepoKey
	said  []string         // what the server was told last
}

// A reply is what a host has said about a repository.
type reply struct {
	yes  time.Time         // when it said last that the person can read it, or zero
	keys map[string]string // of the boards, by their IDs
}

func (r reply) counts() bool { return time.Since(r.yes) < yesCounts }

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
func (r *readable) look(ctx context.Context, again bool) {
	folders, err := r.folders()
	if err != nil {
		logger.Main.WarnContext(ctx, "which repositories the person can read is not up to date", "error", err)
		return
	}
	r.mu.Lock()
	maps.DeleteFunc(r.asked, func(repo string, _ reply) bool { return folders[repo] == nil })
	r.mu.Unlock()
	var questions errgroup.Group
	questions.SetLimit(askedAtOnce)
	for repo, in := range folders {
		if again || !r.has(repo) {
			questions.Go(func() error { r.askAbout(ctx, repo, in); return nil })
		}
	}
	_ = questions.Wait() // none fails: a host that does not say yes says no
}

// folders returns the folders of the workspaces by the repository that they are checked out
// from. A folder that has no address at a host is left out.
func (r *readable) folders() (map[string][]string, error) {
	list, err := r.workspaces(nil)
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
			if repo := coordinator.RepoKey(folder); repo != "" {
				folders[repo] = append(folders[repo], folder)
			}
		}
	}
	return folders, nil
}

// askAbout asks the host of a repository. The folders can have different ways to it, such as
// one with a key and one with a password, and one that works is enough.
func (r *readable) askAbout(ctx context.Context, repo string, folders []string) {
	var said reply
	for _, folder := range folders {
		keys, err := r.ask(ctx, folder)
		if err == nil {
			// By the clock on the wall, because the other one stands still while the computer sleeps.
			said = reply{time.Now().Round(0), keys.Boards}
			break
		}
		logger.Main.InfoContext(ctx, "a host does not let the person read a repository", "repository", repo, "error", err)
	}
	if ctx.Err() != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.asked == nil {
		r.asked = map[string]reply{}
	}
	if last := r.asked[repo]; said.yes.IsZero() {
		said = last // which counts for a while
	}
	r.asked[repo] = said
}

// has reports whether the person can read a repository.
func (r *readable) has(repo string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.asked[repo].counts()
}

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

// names returns the repositories that the person can read. The lock is held.
func (r *readable) names() []string {
	var names []string
	for repo, said := range r.asked {
		if said.counts() {
			names = append(names, repo)
		}
	}
	slices.Sort(names)
	return names
}

// isNews reports whether the server was told something else last.
func (r *readable) isNews() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !slices.Equal(r.said, r.names())
}

// manifest returns what builds the registration of this instance. It names the repositories
// that the person can read, and neither a folder nor any other repository.
func (r *readable) manifest(instanceID, version string) func() coordinator.Manifest {
	return func() coordinator.Manifest {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.said = r.names()
		var refs []coordinator.WorkspaceRef
		for _, repo := range r.said {
			refs = append(refs, coordinator.WorkspaceRef{Remote: repo, Readable: true})
		}
		return coordinator.NewManifest(instanceID, version, refs, []string{"comments"})
	}
}
