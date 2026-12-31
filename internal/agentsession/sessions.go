// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"

	"github.com/google/uuid"
)

// SessionMeta describes a single agent session.
type SessionMeta struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
	Archived bool      `json:"archived,omitzero"`
	// Project is the one that the chat belongs to, and empty for the first one of the workspace.
	Project string `json:"project,omitempty"`
	// Unread is set while the last answer has not been on a screen.
	Unread bool `json:"unread,omitzero"`
	// AutoArchivedByTaskLifecycle is true when the thread was archived
	// automatically because its pinned task left the backlog/waiting state.
	// Cleared when the thread is manually unarchived.
	AutoArchivedByTaskLifecycle bool `json:"auto_archived_by_task_lifecycle,omitzero"`
}

// threadManifest is the on-disk shape of threads.json.
type threadManifest struct {
	Version int           `json:"version"`
	Threads []SessionMeta `json:"threads"`
}

// activeThreadFile is the on-disk shape of active.json.
type activeThreadFile struct {
	ActiveThreadID string `json:"active_thread_id"`
}

const (
	threadsManifestFile = "threads.json"
	activeThreadJSON    = "active.json"
	threadsSubdir       = "threads"
	threadManifestV1    = 1
)

// Manager owns the set of agent sessions for a single
// workspace-group fingerprint. Each thread has its own on-disk
// [ConversationStore] under threads/<id>/. The manager persists the
// ordered list of threads in threads.json and the UI's active-thread
// preference in active.json.
//
// Manager is safe for concurrent use.
type Manager struct {
	root string

	mu       sync.Mutex
	manifest threadManifest
	active   string
	stores   map[string]*ConversationStore
	waiting  []Outgoing // the first sent first
	giving   string     // the one that is being handed to the agent
	given    []Outgoing // those in their chats that have no reply yet
}

// NewThreadManager opens the chats in root.
func NewThreadManager(root string) (*Manager, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	tm := &Manager{root: root, stores: map[string]*ConversationStore{}}
	if err := tm.load(); err != nil {
		return nil, err
	}
	return tm, nil
}

func (m *Manager) load() error {
	data, err := wholefile.Read(filepath.Join(m.root, threadsManifestFile))
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &m.manifest, jsonopt.Read); err != nil {
			return fmt.Errorf("thread manifest: %w", err)
		}
	case errors.Is(err, os.ErrNotExist): // nobody has written anything yet
	default:
		return fmt.Errorf("read thread manifest: %w", err)
	}
	if err := m.loadActive(); err != nil {
		return err
	}
	m.ensureValidActive()
	return m.loadWaiting()
}

func (m *Manager) loadActive() error {
	data, err := wholefile.Read(filepath.Join(m.root, activeThreadJSON))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var f activeThreadFile
	if err := json.Unmarshal(data, &f, jsonopt.Read); err != nil {
		//nolint:nilerr // a file that does not parse leaves the first visible thread active
		return nil
	}
	m.active = f.ActiveThreadID
	return nil
}

// ensureValidActive falls back to the first visible thread when the stored one is
// missing or archived.
func (m *Manager) ensureValidActive() {
	if i := m.indexOf(m.active); i < 0 || m.manifest.Threads[i].Archived {
		m.activateFirstVisible()
	}
}

// activateFirstVisible makes the first thread that is not archived the active
// one, or none when all are.
func (m *Manager) activateFirstVisible() {
	m.active = ""
	if i := slices.IndexFunc(m.manifest.Threads, func(t SessionMeta) bool { return !t.Archived }); i >= 0 {
		m.active = m.manifest.Threads[i].ID
	}
	// Without the file the next start chooses in the same way.
	_ = m.writeActive()
}

// List returns the threads in manifest order, optionally including
// archived ones.
func (m *Manager) List(includeArchived bool) []SessionMeta {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]SessionMeta, 0, len(m.manifest.Threads))
	for _, t := range m.manifest.Threads {
		if !includeArchived && t.Archived {
			continue
		}
		out = append(out, t)
	}
	return out
}

// Create adds a thread to a project and returns its metadata. Without a name it is called
// "Chat N". The session says what the thread is about; the zero value leaves that
// to its first message. The first one is active; no later one becomes it.
func (m *Manager) Create(name, project string, session ResumeInfo) (SessionMeta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if name == "" {
		name = m.nextDefaultName()
	}
	now := time.Now().UTC()
	meta := SessionMeta{ID: newThreadID(), Name: name, Project: project, Created: now, Updated: now}
	conversation, err := NewConversationStore(m.threadDir(meta.ID))
	if err == nil && cmp.Or(session.SessionID, session.FocusedSpec, session.FocusedTask) != "" {
		err = conversation.SaveSession(session)
	}
	if err == nil {
		err = m.saveThreads(append(slices.Clone(m.manifest.Threads), meta))
	}
	if err != nil {
		// A folder that no thread refers to is never read.
		_ = os.RemoveAll(m.threadDir(meta.ID))
		return SessionMeta{}, err
	}
	m.stores[meta.ID] = conversation
	if m.active == "" {
		m.activateFirstVisible()
	}
	return meta, nil
}

// nextDefaultName returns "Chat N" where N is the next unused index
// based on existing "Chat <n>" names.
func (m *Manager) nextDefaultName() string {
	highest := 0
	for _, t := range m.manifest.Threads {
		if n, ok := parseChatN(t.Name); ok && n > highest {
			highest = n
		}
	}
	return fmt.Sprintf("Chat %d", highest+1)
}

// IsDefaultThreadName reports whether name is still an auto-generated
// "Chat N" name — i.e. the user (or auto-titler) has not titled the thread.
func IsDefaultThreadName(name string) bool {
	_, ok := parseChatN(name)
	return ok
}

// Rename changes a thread's display name.
func (m *Manager) Rename(id, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrThreadNameMissing
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.change(id, func(t *SessionMeta) { t.Name = name })
}

// Title names a thread that nobody has named yet, and leaves every other one as it is.
func (m *Manager) Title(id, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.change(id, func(t *SessionMeta) {
		if name = strings.TrimSpace(name); name != "" && IsDefaultThreadName(t.Name) {
			t.Name = name
		}
	})
}

// MoveToProject has a thread belong to another project.
func (m *Manager) MoveToProject(id, to string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.change(id, func(t *SessionMeta) { t.Project = to })
}

// Archive hides a thread and keeps its files.
func (m *Manager) Archive(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.archive(id, false)
}

func (m *Manager) archive(id string, byTask bool) error {
	err := m.change(id, func(t *SessionMeta) {
		t.Archived = true
		t.AutoArchivedByTaskLifecycle = t.AutoArchivedByTaskLifecycle || byTask
	})
	if err == nil && m.active == id {
		m.activateFirstVisible()
	}
	return err
}

// Unarchive shows an archived thread again. It leaves AutoArchivedByTaskLifecycle
// as it is: a thread that is visible and has the flag was brought back by the
// user, and CascadeArchiveForTask does not hide it a second time.
func (m *Manager) Unarchive(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.change(id, func(t *SessionMeta) { t.Archived = false })
}

// Delete removes an archived thread and its conversation for good. A visible one
// is refused, because a turn may be running in it.
func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.indexOf(id)
	if i < 0 {
		return ErrThreadNotFound
	}
	if !m.manifest.Threads[i].Archived {
		return ErrThreadNotArchived
	}
	if err := m.saveThreads(slices.Delete(slices.Clone(m.manifest.Threads), i, i+1)); err != nil {
		return err
	}
	delete(m.stores, id)
	// A message without its thread is dropped at the next start.
	_ = m.dropWaiting(func(o Outgoing) bool { return o.Thread == id })
	// A folder that no thread refers to is never read.
	_ = os.RemoveAll(m.threadDir(id))
	return nil
}

// CascadeArchiveForTask archives the visible threads about a task that can no
// longer change, and returns their ids. It leaves out the threads that the user
// brought back after an earlier call.
func (m *Manager) CascadeArchiveForTask(taskID string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var archived []string
	for _, t := range slices.Clone(m.manifest.Threads) {
		if t.Archived || t.AutoArchivedByTaskLifecycle || !m.isAbout(t.ID, taskID) {
			continue
		}
		if err := m.archive(t.ID, true); err != nil {
			return archived, err
		}
		archived = append(archived, t.ID)
	}
	return archived, nil
}

// CascadeUnarchiveForTask shows the threads again that CascadeArchiveForTask
// archived for the task.
func (m *Manager) CascadeUnarchiveForTask(taskID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range slices.Clone(m.manifest.Threads) {
		if !t.Archived || !t.AutoArchivedByTaskLifecycle || !m.isAbout(t.ID, taskID) {
			continue
		}
		if err := m.change(t.ID, func(t *SessionMeta) {
			t.Archived = false
			t.AutoArchivedByTaskLifecycle = false
		}); err != nil {
			return err
		}
	}
	return nil
}

// isAbout reports whether the thread was started for the task. A thread that
// cannot be read is about none.
func (m *Manager) isAbout(id, taskID string) bool {
	conversation, err := m.storeLocked(id)
	if err != nil {
		return false
	}
	session, err := conversation.LoadSession()
	return err == nil && session.FocusedTask == taskID
}

// Meta returns the metadata for a thread.
func (m *Manager) Meta(id string) (SessionMeta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.indexOf(id)
	if i < 0 {
		return SessionMeta{}, ErrThreadNotFound
	}
	return m.manifest.Threads[i], nil
}

// Store returns the on-disk conversation store for a thread, creating
// it lazily on first access. Returns ErrThreadNotFound if id is unknown.
func (m *Manager) Store(id string) (*ConversationStore, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.storeLocked(id)
}

func (m *Manager) storeLocked(id string) (*ConversationStore, error) {
	if s, ok := m.stores[id]; ok {
		return s, nil
	}
	if m.indexOf(id) < 0 {
		return nil, ErrThreadNotFound
	}
	s, err := NewConversationStore(m.threadDir(id))
	if err != nil {
		return nil, err
	}
	m.stores[id] = s
	return s, nil
}

// Used reports whether somebody has written into one of the chats.
func (m *Manager) Used() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.ContainsFunc(m.manifest.Threads, func(t SessionMeta) bool {
		said, err := os.Stat(filepath.Join(m.threadDir(t.ID), messagesFile))
		return err == nil && said.Size() > 0
	})
}

// ActiveID returns the UI's current active thread ID. Empty string if
// no threads exist (e.g. all archived).
func (m *Manager) ActiveID() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active
}

// SetActiveID records a new active thread.
func (m *Manager) SetActiveID(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.indexOf(id)
	switch {
	case i < 0:
		return ErrThreadNotFound
	case m.manifest.Threads[i].Archived:
		return ErrThreadArchived
	}
	m.active = id
	return m.writeActive()
}

// Written records that a person has written in a thread, who has read what is there.
func (m *Manager) Written(id string) { m.happened(id, false) }

// Replied records that a thread has an answer that nobody has read.
func (m *Manager) Replied(id string) { m.happened(id, true) }

func (m *Manager) happened(id string, unread bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Only the order of a list and what it says of the thread depend on it.
	_ = m.change(id, func(t *SessionMeta) { t.Unread = unread })
}

// Read records that a person has read what is in a thread. Nothing has happened in it.
func (m *Manager) Read(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.indexOf(id)
	if i < 0 {
		return ErrThreadNotFound
	}
	threads := slices.Clone(m.manifest.Threads)
	threads[i].Unread = false
	return m.saveThreads(threads)
}

// Why an operation on a thread was refused.
var (
	ErrThreadNotFound    = errors.New("thread: not found")
	ErrThreadNotArchived = errors.New("thread: not archived")
	ErrThreadArchived    = errors.New("thread: archived")
	ErrThreadNameMissing = errors.New("thread: name is required")
)

// indexOf returns the place of a thread in the manifest, or -1.
func (m *Manager) indexOf(id string) int {
	return slices.IndexFunc(m.manifest.Threads, func(t SessionMeta) bool { return t.ID == id })
}

// change applies apply to one thread and stores it as updated now. The thread
// stays as it was when it cannot be stored.
func (m *Manager) change(id string, apply func(*SessionMeta)) error {
	i := m.indexOf(id)
	if i < 0 {
		return ErrThreadNotFound
	}
	threads := slices.Clone(m.manifest.Threads)
	apply(&threads[i])
	threads[i].Updated = time.Now().UTC()
	return m.saveThreads(threads)
}

func (m *Manager) threadDir(id string) string {
	return filepath.Join(m.root, threadsSubdir, id)
}

// saveThreads replaces the threads, oldest first, once they are on disk.
func (m *Manager) saveThreads(threads []SessionMeta) error {
	slices.SortStableFunc(threads, func(a, b SessionMeta) int { return a.Created.Compare(b.Created) })
	next := threadManifest{Version: threadManifestV1, Threads: threads}
	if err := wholefile.WriteJSON(filepath.Join(m.root, threadsManifestFile), next, 0o644); err != nil {
		return err
	}
	m.manifest = next
	return nil
}

func (m *Manager) writeActive() error {
	return wholefile.WriteJSON(filepath.Join(m.root, activeThreadJSON), activeThreadFile{ActiveThreadID: m.active}, 0o644)
}

func newThreadID() string {
	id, err := uuid.NewV7()
	if err != nil {
		// NewV7 only errors on entropy failure; fall back to random v4.
		return uuid.New().String()
	}
	return id.String()
}

// parseChatN returns N if name is "Chat <N>" with integer N; otherwise
// (0, false). Used to derive the next default name.
func parseChatN(name string) (int, bool) {
	const prefix = "Chat "
	if !strings.HasPrefix(name, prefix) {
		return 0, false
	}
	n := 0
	rest := name[len(prefix):]
	if rest == "" {
		return 0, false
	}
	for _, r := range rest {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, true
}
