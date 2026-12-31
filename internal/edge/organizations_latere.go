// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"latere.ai/x/pkg/wait"

	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/workspace"
)

// latereOrganizations are the organizations at Latere that this computer knows: those of the
// person who is signed in, and those that some workspace belongs to. What the service has said last
// is in a file, so that they have their names without a network and without a sign-in.
type latereOrganizations struct {
	keeper *login.Keeper // nil where a sign-in has no place
	path   string

	mu      sync.Mutex
	known   []latereOrganization
	learned int // how often they have changed since the start
}

type latereOrganization struct {
	ID   string `json:"id"` // at Latere
	Name string `json:"name"`
	// Member is the person who is in it, by their ID, as far as the service has said that last.
	Member string `json:"member,omitempty"`
}

func openLatereOrganizations(configDir string, keeper *login.Keeper) *latereOrganizations {
	l := &latereOrganizations{keeper: keeper, path: filepath.Join(configDir, "latere-organizations.json")}
	content, err := wholefile.Read(l.path)
	if err == nil {
		err = json.Unmarshal(content, &l.known, jsonopt.Read)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		logger.Main.Warn("the names of the organizations at Latere are not known until somebody signs in", "error", err)
	}
	return l
}

// follow keeps them up to date until ctx ends, and calls changed when there are others or when
// somebody else is signed in: any program of the person can do that.
func (l *latereOrganizations) follow(ctx context.Context, changed func()) {
	if l.keeper == nil {
		return
	}
	was := l.mark()
	for {
		// It asks the service every few minutes and has the answer of the last time meanwhile. What
		// fails is in the log of who asks for the person in a page.
		if person, _ := l.keeper.Person(ctx); person != nil {
			l.learn(person)
		}
		if is := l.mark(); is != was {
			was = is
			changed()
		}
		if wait.Sleep(ctx, lookEvery) != nil {
			return
		}
	}
}

// mark is another one after each change.
func (l *latereOrganizations) mark() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return fmt.Sprint(l.keeper.Who(), " ", l.keeper.Organization(), " ", l.learned)
}

// learn takes over what the service says about a person.
func (l *latereOrganizations) learn(person *login.Person) {
	if person.Organizations == nil { // it did not say in which ones they are
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	known := slices.Clone(l.known)
	for i, o := range known {
		if o.Member == person.Sub {
			known[i].Member = ""
		}
	}
	for _, o := range person.Organizations {
		is := latereOrganization{ID: o.ID, Name: o.Name, Member: person.Sub}
		if i := slices.IndexFunc(known, func(k latereOrganization) bool { return k.ID == o.ID }); i >= 0 {
			known[i] = is
		} else {
			known = append(known, is)
		}
	}
	if slices.Equal(known, l.known) {
		return
	}
	l.known = known
	l.learned++
	if err := wholefile.WriteJSON(l.path, known, 0o600); err != nil {
		logger.Main.Warn("the names of the organizations at Latere are asked for again after the next start", "error", err)
	}
}

// has reports whether the person who is signed in belongs to the organization that a workspace
// would name.
func (l *latereOrganizations) has(organization string) bool {
	id, atLatere := strings.CutPrefix(organization, workspace.AtLatere)
	if l.keeper == nil || !atLatere {
		return false
	}
	who := l.keeper.Who()
	l.mu.Lock()
	defer l.mu.Unlock()
	return who != "" && slices.ContainsFunc(l.known, func(o latereOrganization) bool { return o.ID == id && o.Member == who })
}

// signedInFor returns the organization that the sign-in itself is for, as workspaces name it, or "".
func (l *latereOrganizations) signedInFor() string {
	if l.keeper == nil {
		return ""
	}
	if id := l.keeper.Organization(); id != "" {
		return workspace.AtLatere + id
	}
	return ""
}

// organizationAtLatere is an organization at latere.ai.
//
//ts:export OrganizationAtLatere
type organizationAtLatere struct {
	ID   string `json:"id"`   // names it in the workspaces
	Name string `json:"name"` // empty when it is not known
	// Member reports whether the person who is signed in belongs to it. Another one is here
	// because workspaces belong to it.
	Member bool `json:"member"`
}

// list returns those of the person who is signed in, and of the others those that a workspace
// belongs to.
func (l *latereOrganizations) list(workspaces []workspace.Workspace) []organizationAtLatere {
	list := []organizationAtLatere{}
	who := ""
	if l.keeper != nil {
		who = l.keeper.Who()
	}
	l.mu.Lock()
	known := slices.Clone(l.known)
	l.mu.Unlock()
	named := map[string]bool{}
	for _, ws := range workspaces {
		if strings.HasPrefix(ws.Organization, workspace.AtLatere) {
			named[ws.Organization] = true
		}
	}
	for _, o := range known {
		is := organizationAtLatere{ID: workspace.AtLatere + o.ID, Name: o.Name, Member: who != "" && o.Member == who}
		if is.Member || named[is.ID] {
			list = append(list, is)
		}
		delete(named, is.ID)
	}
	for id := range named {
		list = append(list, organizationAtLatere{ID: id})
	}
	slices.SortFunc(list, func(a, b organizationAtLatere) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})
	return list
}
