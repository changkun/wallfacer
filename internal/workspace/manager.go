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
	"sync/atomic"

	"latere.ai/x/wallfacer/internal/envconfig"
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

// Snapshot holds the immutable state of a workspace configuration at a point in time.
// Callers receive copies (via cloneSnapshot) so they cannot mutate manager internals.
type Snapshot struct {
	WorkspaceID   string       // stable id of the active workspace (empty for ad-hoc/legacy path switches pre-migration)
	Workspaces    []string     // sorted, deduplicated absolute paths (the active workspace's folders)
	Store         *store.Store // scoped task store for this workspace set (may be shared across snapshots)
	ScopedDataDir string       // per-workspace-key data directory under the global data dir
	Key           string       // the active workspace's stable DataKey; addresses ScopedDataDir and agent-session storage
	Generation    uint64       // monotonically increasing counter; incremented on each successful Switch
}

// activeGroup tracks a workspace group whose store is still open, either
// because it is the currently viewed group or because it has active tasks.
type activeGroup struct {
	snapshot  Snapshot
	taskCount atomic.Int32 // in-progress + committing tasks (managed by Runner)
}

// storeHasActiveTasks reports whether the store has any tasks in a non-terminal
// state (in_progress, committing, waiting). Used alongside taskCount to decide
// whether a store can be safely closed.
func storeHasActiveTasks(s *store.Store) bool {
	if s == nil {
		return false
	}
	return s.CountByStatus(store.TaskStatusInProgress) > 0 ||
		s.CountByStatus(store.TaskStatusCommitting) > 0 ||
		s.CountByStatus(store.TaskStatusWaiting) > 0
}

// pendingSwap carries the before/after snapshots and a cleanup callback
// for an in-flight Switch operation. cleanup closes next.Store on failure
// paths; it is cleared to a no-op once the swap commits successfully.
type pendingSwap struct {
	previous Snapshot
	next     Snapshot
	cleanup  func() // closes next.Store; set to a no-op after successful commit
}

// Manager coordinates workspace switching, store lifecycle, and change subscriptions.
//
// Lock ordering: mu must be acquired before subsMu. The two locks are kept
// separate so that publishing to subscribers (which only needs subsMu) does not
// block concurrent Snapshot reads (which only need mu.RLock).
type Manager struct {
	configDir string // ~/.wallfacer/ — workspace groups and instructions live here
	dataDir   string // per-workspace scoped data directories
	envFile   string // .env file path for persisting WALLFACER_WORKSPACES

	mu           sync.RWMutex            // guards current, nextGen, and activeGroups
	current      Snapshot                // the currently "viewed" workspace group
	nextGen      uint64                  // next generation counter to assign
	activeGroups map[string]*activeGroup // key = Snapshot.Key; groups with open stores

	// persistMu serializes the read-modify-write cycle over workspaces.json so
	// concurrent CRUD/Switch calls cannot clobber each other's records. It is
	// always the outermost lock: nested manager calls (Switch, activate) run
	// after it is released, so it never overlaps with mu.
	persistMu sync.Mutex

	subsMu    sync.Mutex // guards subs and nextSubID; separate from mu to avoid lock ordering issues
	subs      map[int]chan Snapshot
	nextSubID int

	// newStore is the factory used to open scoped stores. It defaults to
	// store.NewFileStore and can be replaced in tests to intercept created stores.
	newStore func(dir string) (*store.Store, error)

	storeOpenMu sync.Mutex // guards storeOpen and onDelete
	storeOpen   []func(Snapshot)
	onDelete    []func(*store.Store)
}

// NewManager creates a Manager and switches to the initial workspace set.
func NewManager(configDir, dataDir, envFile string, initial []string) (*Manager, error) {
	m := &Manager{
		configDir:    configDir,
		dataDir:      dataDir,
		envFile:      envFile,
		subs:         make(map[int]chan Snapshot),
		activeGroups: make(map[string]*activeGroup),
		newStore:     store.NewFileStore,
	}
	initial = m.startupWorkspaces(initial)
	if _, err := m.Switch(initial); err != nil {
		return nil, err
	}
	return m, nil
}

// startupWorkspaces determines the initial workspace set. The nil vs empty-slice
// distinction is intentional: nil means "restore last session" (load from disk),
// while an empty slice means "start with no workspaces" (suppress restore).
func (m *Manager) startupWorkspaces(initial []string) []string {
	if initial != nil {
		return initial
	}
	groups, err := LoadGroups(m.configDir)
	if err != nil || len(groups) == 0 {
		return nil
	}
	// Restore the most-recent group whose paths still validate. A saved
	// group can reference a directory that was since deleted or moved (a
	// /tmp throwaway workspace, an unmounted volume, a renamed repo); such
	// a stale group must not fatal server startup. Skip invalid groups with
	// a warning and fall through to the next; if none are valid, start with
	// no workspace so the picker opens instead of crashing.
	for _, g := range groups {
		if _, verr := validate(g.Folders); verr != nil {
			logger.Main.Warn("skipping invalid saved workspace at startup",
				"folders", g.Folders, "error", verr)
			continue
		}
		return cloneStrings(g.Folders)
	}
	return nil
}

// NewStatic creates a Manager with a fixed workspace set that cannot be switched.
// It bypasses path validation and env persistence — useful for testing and for
// CLI subcommands that operate on a known workspace.
func NewStatic(store *store.Store, workspaces []string) *Manager {
	m := &Manager{
		subs:         make(map[int]chan Snapshot),
		activeGroups: make(map[string]*activeGroup),
	}
	ws := cloneStrings(workspaces)
	m.current = Snapshot{
		Workspaces: ws,
		Store:      store,
		Generation: 1,
	}
	if len(ws) > 0 {
		m.current.Key = prompts.WorkspaceDataKey(ws)
	}
	if store != nil {
		m.current.ScopedDataDir = store.DataDir()
	}
	m.nextGen = m.current.Generation
	m.activeGroups[m.current.Key] = &activeGroup{snapshot: m.current}
	return m
}

// Snapshot returns a copy of the current workspace state.
func (m *Manager) Snapshot() Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneSnapshot(m.current)
}

// Store returns the current scoped store, if any.
func (m *Manager) Store() (*store.Store, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current.Store, m.current.Store != nil
}

// Workspaces returns a copy of the current workspace paths.
func (m *Manager) Workspaces() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneStrings(m.current.Workspaces)
}

// Subscribe returns a channel that receives snapshots on workspace changes.
// The channel is buffered (capacity 8) so slow consumers do not block the
// manager; if the buffer is full, the snapshot is silently dropped.
func (m *Manager) Subscribe() (int, <-chan Snapshot) {
	m.subsMu.Lock()
	defer m.subsMu.Unlock()
	id := m.nextSubID
	m.nextSubID++
	ch := make(chan Snapshot, 8)
	m.subs[id] = ch
	return id, ch
}

// Unsubscribe removes a subscription and closes its channel.
func (m *Manager) Unsubscribe(id int) {
	m.subsMu.Lock()
	ch, ok := m.subs[id]
	delete(m.subs, id)
	m.subsMu.Unlock()
	if ok {
		close(ch)
	}
}

// Switch validates and normalizes paths, then transitions the manager to the
// new workspace set. It short-circuits when the normalized set matches the
// current workspaces. All external side effects (store creation, instructions,
// workspace groups, env file) are applied before the atomic swap; every
// failure path closes the candidate store so it does not accumulate.
//
// Multi-store lifecycle: if the previous group has running tasks
// (taskCount > 0), its store is kept open in activeGroups. If switching to a
// key that is already in activeGroups, the existing store is reused.
func (m *Manager) Switch(paths []string) (Snapshot, error) {
	validated, err := validate(paths)
	if err != nil {
		return Snapshot{}, err
	}

	// Short-circuit: no-op when the normalized workspace set is unchanged.
	// Only after the first successful Switch (generation > 0) so that the
	// initial Switch call in NewManager always proceeds and creates the store.
	m.mu.RLock()
	sameSet := m.current.Generation > 0 && slices.Equal(validated, m.current.Workspaces)
	m.mu.RUnlock()
	if sameSet {
		return m.Snapshot(), nil
	}

	// Resolve (or transitionally create) the workspace record backing these
	// folders, assigning a stable id and DataKey if missing. This is what binds
	// the active snapshot to a stable storage handle instead of a path hash.
	ws, err := m.resolveWorkspaceForPaths(validated)
	if err != nil {
		return Snapshot{}, fmt.Errorf("resolve workspace: %w", err)
	}
	return m.activate(ws)
}

// activate installs `ws` as the current workspace: it opens or reuses the store
// keyed by ws.DataKey (NOT by the folder paths), persists the active folder set
// to the env file, performs the atomic snapshot swap, and publishes. ws.Folders
// must already be validated/normalized and ws.DataKey must be non-empty.
//
// Because the store is keyed by DataKey, changing a workspace's folders (via
// UpdateFolders) keeps pointing at the same store; only Switch/SwitchByID, which
// move between distinct workspaces, route through here.
func (m *Manager) activate(ws Workspace) (Snapshot, error) {
	// Determine the factory to use (supports injection in tests).
	newStoreFn := m.newStore
	if newStoreFn == nil {
		newStoreFn = store.NewFileStore
	}

	key := ws.DataKey
	if key == "" {
		// Defensive: resolve/SwitchByID guarantee a key, but never address
		// data/<""> if a malformed record slips through.
		key = prompts.WorkspaceDataKey(ws.Folders)
	}
	validated := ws.Folders

	// Build the candidate snapshot. All external side effects happen here,
	// before the atomic swap, so the manager is never left in a partial state.
	swap := pendingSwap{
		next: Snapshot{
			WorkspaceID:   ws.ID,
			Key:           key,
			ScopedDataDir: filepath.Join(m.dataDir, key),
		},
	}

	// Check if a store for this key is already active (e.g. switching back
	// to a group that still has running tasks). Reuse it instead of creating
	// a new one.
	var reusedStore bool
	m.mu.RLock()
	if ag, ok := m.activeGroups[key]; ok && ag.snapshot.Store != nil && !ag.snapshot.Store.IsClosed() {
		swap.next.Store = ag.snapshot.Store
		reusedStore = true
	}
	m.mu.RUnlock()

	if !reusedStore {
		s, err := newStoreFn(swap.next.ScopedDataDir)
		if err != nil {
			return Snapshot{}, fmt.Errorf("open scoped store: %w", err)
		}
		swap.next.Store = s
	}

	// cleanup is idempotent; called on every failure path to release the
	// candidate store. Cleared to a no-op after the swap commits. Reused
	// stores must NOT be closed on failure — they belong to an active group.
	closed := false
	swap.cleanup = func() {
		if !closed && !reusedStore {
			closed = true
			swap.next.Store.Close()
		}
	}

	if m.envFile != "" {
		encoded := envconfig.FormatWorkspaces(validated)
		if err := envconfig.Update(m.envFile, envconfig.Updates{
			Workspaces: &encoded,
		}); err != nil {
			swap.cleanup()
			return Snapshot{}, fmt.Errorf("persist workspaces: %w", err)
		}
	}

	if !reusedStore {
		opened := swap.next
		opened.Workspaces = validated
		m.runStoreOpen(opened)
	}

	// All external effects succeeded: atomically install the new snapshot
	// and update activeGroups. The write lock ensures no concurrent reader
	// sees a partially updated state (e.g. current.Store pointing to the
	// previous group while current.Key already identifies the new one).
	m.mu.Lock()
	m.nextGen++
	swap.next.Generation = m.nextGen
	swap.next.Workspaces = validated
	swap.previous = m.current // capture actual current under write lock (not the earlier RLock copy)
	m.current = swap.next

	// Update activeGroups: add/update the new group's entry.
	if ag, ok := m.activeGroups[key]; ok {
		ag.snapshot = swap.next // update snapshot but preserve taskCount
	} else {
		m.activeGroups[key] = &activeGroup{snapshot: swap.next}
	}

	// Decide whether the previous group's store should be closed.
	// Keep the store alive if it has running tasks (taskCount > 0) OR
	// non-terminal tasks (waiting, in_progress, committing) that watchers
	// need to process.
	previousKey := swap.previous.Key
	var closePrevious bool
	var previousStore *store.Store
	if previousKey != key {
		if ag, ok := m.activeGroups[previousKey]; ok {
			if ag.taskCount.Load() == 0 && !storeHasActiveTasks(ag.snapshot.Store) {
				closePrevious = true
				previousStore = ag.snapshot.Store
				delete(m.activeGroups, previousKey)
			}
		}
	}

	snapshot := cloneSnapshot(m.current)
	m.mu.Unlock()

	// Mark the swap as committed so the cleanup no-op is safe, then publish.
	swap.cleanup = func() {} // no-op: next.Store is now owned by m.current
	m.publish(snapshot)

	// Close the previous store outside the lock if it was marked for cleanup.
	if closePrevious && previousStore != nil {
		previousStore.Close()
	}

	return snapshot, nil
}

// AllActiveSnapshots returns cloned snapshots for all groups with open stores
// (the viewed group plus any groups with running tasks).
func (m *Manager) AllActiveSnapshots() []Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Snapshot, 0, len(m.activeGroups))
	for _, ag := range m.activeGroups {
		out = append(out, cloneSnapshot(ag.snapshot))
	}
	return out
}

// OnStoreOpen registers fn to run once for every store the manager opens: at
// once for the stores already open, and later for each new one before anything
// else can reach it. A store that is closed and opened again counts as new.
// fn must not call back into the manager to switch workspaces.
func (m *Manager) OnStoreOpen(fn func(Snapshot)) {
	m.storeOpenMu.Lock()
	m.storeOpen = append(m.storeOpen, fn)
	m.storeOpenMu.Unlock()
	for _, snap := range m.AllActiveSnapshots() {
		if snap.Store != nil {
			fn(snap)
		}
	}
}

// OnDelete registers fn to run when a workspace is deleted, with the store of
// its tasks, right before the store is wiped. It clears away what the tasks have
// outside the store.
func (m *Manager) OnDelete(fn func(*store.Store)) {
	m.storeOpenMu.Lock()
	defer m.storeOpenMu.Unlock()
	m.onDelete = append(m.onDelete, fn)
}

func (m *Manager) runStoreOpen(snap Snapshot) {
	m.storeOpenMu.Lock()
	fns := slices.Clone(m.storeOpen)
	m.storeOpenMu.Unlock()
	for _, fn := range fns {
		fn(cloneSnapshot(snap))
	}
}

// FoldersForKey returns the folders of the workspace whose data key is key. It
// answers for a workspace that is no longer open as well, from the saved
// records, and returns nil for an unknown key.
func (m *Manager) FoldersForKey(key string) []string {
	m.mu.RLock()
	ag, ok := m.activeGroups[key]
	var folders []string
	if ok {
		folders = cloneStrings(ag.snapshot.Workspaces)
	}
	m.mu.RUnlock()
	if ok {
		return folders
	}
	groups, err := LoadGroups(m.configDir)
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

// StoreForKey returns the store for a workspace key, if it is still active.
func (m *Manager) StoreForKey(key string) (*store.Store, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ag, ok := m.activeGroups[key]
	if !ok {
		return nil, false
	}
	return ag.snapshot.Store, ag.snapshot.Store != nil
}

// IncrementTaskCount marks a new running task in the given workspace group.
// RLock suffices because activeGroup.taskCount is an atomic.Int32, and the
// activeGroups map entry is only deleted by DecrementAndCleanup (under write lock)
// which waits until the count reaches zero first.
func (m *Manager) IncrementTaskCount(key string) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if ag, ok := m.activeGroups[key]; ok {
		ag.taskCount.Add(1)
	}
}

// DecrementAndCleanup decrements the task count for the given workspace group.
// If the count reaches zero and the group is not the currently viewed group,
// the group's store is closed and the entry is removed from activeGroups.
// A write lock is used to atomically check the count and remove the entry,
// preventing a race where a new task could be created between decrement and cleanup.
func (m *Manager) DecrementAndCleanup(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ag, ok := m.activeGroups[key]
	if !ok {
		return
	}
	newCount := ag.taskCount.Add(-1)
	if newCount > 0 {
		return
	}
	// Count reached zero. Clean up if this is not the viewed group AND the
	// store has no non-terminal tasks. The write lock here is critical: it
	// prevents a race where IncrementTaskCount (under RLock) could bump the
	// count between our decrement and the delete below.
	if key != m.current.Key && !storeHasActiveTasks(ag.snapshot.Store) {
		if ag.snapshot.Store != nil {
			ag.snapshot.Store.Close()
		}
		delete(m.activeGroups, key)
	}
}

// publish sends the snapshot to all active subscribers. Non-blocking: if a
// subscriber's channel buffer is full, that subscriber's notification is dropped.
func (m *Manager) publish(snapshot Snapshot) {
	m.subsMu.Lock()
	defer m.subsMu.Unlock()
	for _, ch := range m.subs {
		select {
		case ch <- cloneSnapshot(snapshot):
		default:
		}
	}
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

// fromHome returns path with a leading "~" replaced by the home folder of the
// user that the server runs as.
func fromHome(path string) string {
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
		path = fromHome(path)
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

// cloneSnapshot creates a shallow copy of s with the Workspaces slice cloned
// so the caller cannot mutate the manager's internal state.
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
