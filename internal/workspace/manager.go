// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
)

// FileExists reports whether path names an existing regular file. A
// directory at path reports false.
func FileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// Snapshot is an open workspace: what it is, where its data is, and its tasks.
// It is a copy, except for the store.
type Snapshot struct {
	WorkspaceID   string
	Workspaces    []string // its folders: absolute, sorted, without duplicates
	Store         *store.Store
	ScopedDataDir string // the folder of its tasks under the data folder
	Key           string // its DataKey, which names ScopedDataDir and the folder of its chats
}

// openWorkspace is a workspace whose tasks are in memory.
type openWorkspace struct {
	snapshot Snapshot
	holds    int           // how many need it; at 0 it closes
	ready    chan struct{} // closed when the store is there or could not be opened
	err      error         // why it could not be
}

// Config says where a Manager keeps what it has.
type Config struct {
	ConfigDir string // the list of workspaces and the chats
	DataDir   string // one folder of tasks for each workspace, named by its DataKey
	// OpenStore opens the tasks of a workspace, which are in the folder dir.
	OpenStore func(dir string) (*store.Store, error)
}

// Manager owns the list of workspaces and the stores of those that are open.
// Several can be open at once. Each stays open as long as somebody holds it, so
// a store is never closed under a request or an agent.
type Manager struct {
	Config

	// persistMu makes one read, change and write of the list at a time. It is
	// never taken while mu is held.
	persistMu sync.Mutex
	fresh     string // the organization of a new workspace, see Settle; under persistMu

	mu   sync.RWMutex
	open map[string]*openWorkspace // by data key

	subsMu    sync.Mutex
	subs      map[int]chan struct{}
	nextSubID int

	hooksMu   sync.Mutex
	storeOpen []func(Snapshot)
	onDelete  []func(id string, tasks *store.Store)
}

// NewManager returns a manager with no workspace open.
func NewManager(cfg Config) *Manager {
	return &Manager{Config: cfg, open: map[string]*openWorkspace{}, subs: map[int]chan struct{}{}}
}

// Open opens the tasks of a workspace, or joins those who have it open already,
// and keeps it open until release is called. A workspace whose folders are not
// all there is refused with a [FolderError]. One without a folder, which is what
// is left of a list that was lost, can be opened to see its history.
func (m *Manager) Open(id string) (_ Snapshot, release func(), err error) {
	ws, found, err := m.WorkspaceByID(id)
	if err != nil {
		return Snapshot{}, nil, err
	}
	if !found {
		return Snapshot{}, nil, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	folders, err := validate(ws.Folders)
	if err != nil {
		return Snapshot{}, nil, err
	}

	m.mu.Lock()
	o, isOpen := m.open[ws.DataKey]
	if !isOpen {
		o = &openWorkspace{ready: make(chan struct{}), snapshot: Snapshot{
			WorkspaceID:   ws.ID,
			Workspaces:    folders,
			ScopedDataDir: filepath.Join(m.DataDir, ws.DataKey),
			Key:           ws.DataKey,
		}}
		m.open[ws.DataKey] = o
	}
	o.holds++
	m.mu.Unlock()

	if !isOpen {
		m.load(o)
	}
	<-o.ready
	release = sync.OnceFunc(func() { m.release(o) })
	if o.err != nil {
		release()
		return Snapshot{}, nil, o.err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneSnapshot(o.snapshot), release, nil
}

// load reads the tasks of a workspace. Everybody else who opens it meanwhile
// waits for them, and nobody sees them before the OnStoreOpen functions have.
func (m *Manager) load(o *openWorkspace) {
	defer close(o.ready)
	s, err := m.OpenStore(o.snapshot.ScopedDataDir)
	if err != nil {
		o.err = fmt.Errorf("open the tasks of the workspace: %w", err)
		return
	}
	m.mu.RLock()
	snap := cloneSnapshot(o.snapshot)
	m.mu.RUnlock()
	snap.Store = s

	m.hooksMu.Lock()
	fns := slices.Clone(m.storeOpen)
	m.hooksMu.Unlock()
	for _, fn := range fns {
		fn(snap)
	}
	m.mu.Lock()
	o.snapshot.Store = s
	m.mu.Unlock()
	m.changed()
}

// Hold keeps the open workspace with this data key open until release is
// called. For a workspace that is not open it does nothing.
func (m *Manager) Hold(key string) (release func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.open[key]
	if !ok {
		return func() {}
	}
	o.holds++
	return sync.OnceFunc(func() { m.release(o) })
}

func (m *Manager) release(o *openWorkspace) {
	m.mu.Lock()
	o.holds--
	last := o.holds == 0 && m.open[o.snapshot.Key] == o
	if last {
		m.close(o)
	}
	m.mu.Unlock()
	if last {
		m.changed()
	}
}

// close closes the store of a workspace. The caller holds mu, so that nobody
// opens the same folder again before it is done.
func (m *Manager) close(o *openWorkspace) {
	delete(m.open, o.snapshot.Key)
	if o.snapshot.Store != nil {
		o.snapshot.Store.Close()
	}
}

// Opened returns the open workspaces, in no order.
func (m *Manager) Opened() []Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Snapshot, 0, len(m.open))
	for _, o := range m.open {
		if o.snapshot.Store != nil {
			out = append(out, cloneSnapshot(o.snapshot))
		}
	}
	return out
}

// Subscribe returns a channel that tells when a workspace was opened or closed,
// or got other folders or another organization. Several changes at once can be told once.
func (m *Manager) Subscribe() (int, <-chan struct{}) {
	m.subsMu.Lock()
	defer m.subsMu.Unlock()
	id := m.nextSubID
	m.nextSubID++
	ch := make(chan struct{}, 1)
	m.subs[id] = ch
	return id, ch
}

// Unsubscribe removes a subscription and closes its channel.
func (m *Manager) Unsubscribe(id int) {
	m.subsMu.Lock()
	defer m.subsMu.Unlock()
	if ch, ok := m.subs[id]; ok {
		delete(m.subs, id)
		close(ch)
	}
}

func (m *Manager) changed() {
	m.subsMu.Lock()
	defer m.subsMu.Unlock()
	for _, ch := range m.subs {
		select {
		case ch <- struct{}{}:
		default: // it has not looked since the last one
		}
	}
}

// OnStoreOpen registers fn to run for every store that is opened from now on,
// before anything else can reach it. A store that is closed and opened again
// counts as new. fn must not open a workspace.
func (m *Manager) OnStoreOpen(fn func(Snapshot)) {
	m.hooksMu.Lock()
	defer m.hooksMu.Unlock()
	m.storeOpen = append(m.storeOpen, fn)
}

// OnDelete registers fn to run when a workspace is deleted, with its id and the
// store of its tasks, right before the store is wiped. It clears away what the
// tasks have outside the store. What was registered last runs first, because it
// may use what the others clear away.
func (m *Manager) OnDelete(fn func(id string, tasks *store.Store)) {
	m.hooksMu.Lock()
	defer m.hooksMu.Unlock()
	m.onDelete = append(m.onDelete, fn)
}

// FoldersForKey returns the folders of the workspace whose data key is key. It
// answers for a workspace that is no longer open as well, from the saved
// records, and returns nil for an unknown key.
func (m *Manager) FoldersForKey(key string) []string {
	m.mu.RLock()
	o, ok := m.open[key]
	var folders []string
	if ok {
		folders = cloneStrings(o.snapshot.Workspaces)
	}
	m.mu.RUnlock()
	if ok {
		return folders
	}
	groups, err := LoadGroups(m.ConfigDir)
	if err != nil {
		logger.Main.Warn("read workspaces", "error", err)
		return nil
	}
	for _, g := range groups {
		if g.DataKey == key {
			return cloneStrings(g.Folders)
		}
	}
	return nil
}

var (
	// ErrNotFound is returned for a workspace that does not exist.
	ErrNotFound = errors.New("workspace not found")
	// ErrNoFolder is returned when a workspace would be left without a folder.
	ErrNoFolder = errors.New("a workspace needs at least one folder")
	// ErrPathNotAbsolute is the Err of a [FolderError] for a relative path.
	ErrPathNotAbsolute = errors.New("the path is not absolute")
	// ErrNotAFolder is the Err of a [FolderError] for a path that leads to a file.
	ErrNotAFolder = errors.New("not a folder")
)

// FolderError is returned for a folder that a workspace cannot have, because
// its path is not absolute or names no folder that can be read.
type FolderError struct {
	Path string
	Err  error
}

func (e *FolderError) Error() string { return fmt.Sprintf("folder %s: %v", e.Path, e.Err) }
func (e *FolderError) Unwrap() error { return e.Err }

// FromHome returns path with a leading "~" replaced by the home folder of the
// user that the server runs as.
func FromHome(path string) string {
	rest, ok := strings.CutPrefix(path, "~")
	if !ok || rest != "" && !os.IsPathSeparator(rest[0]) {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path // it is refused as a path that is not absolute
	}
	return home + rest
}

// validate checks that all workspace paths are absolute, existing directories
// ("~" stands for the home folder), normalizes each to its lexically clean form,
// and returns a deduplicated, sorted slice. Returns an error for any invalid path.
func validate(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	seen := map[string]struct{}{}
	validated := make([]string, 0, len(paths))
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		path = FromHome(path)
		if !filepath.IsAbs(path) {
			return nil, &FolderError{path, ErrPathNotAbsolute}
		}
		// Normalize to the lexically clean form so callers may pass paths with a
		// trailing slash or redundant separators (e.g. from a UI folder picker).
		path = filepath.Clean(path)
		info, err := os.Stat(path)
		if err != nil {
			return nil, &FolderError{path, err}
		}
		if !info.IsDir() {
			return nil, &FolderError{path, ErrNotAFolder}
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		validated = append(validated, path)
	}
	slices.Sort(validated)
	return validated, nil
}

// cloneSnapshot copies the folders too, so that the caller may change them.
func cloneSnapshot(s Snapshot) Snapshot {
	s.Workspaces = cloneStrings(s.Workspaces)
	return s
}

// cloneStrings returns a copy of in, or nil if in is empty.
func cloneStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	return slices.Clone(in)
}

// dataKeyOf returns the key of a workspace's data. A record of an early version
// has none, and its data is under the key made from its folders.
func dataKeyOf(ws Workspace) string {
	if ws.DataKey != "" {
		return ws.DataKey
	}
	return prompts.WorkspaceDataKey(ws.Folders)
}
