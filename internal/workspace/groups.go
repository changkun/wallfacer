// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// Workspace is an owned, stably-identified set of folder paths. Its identity
// (ID) and its storage handle (DataKey) are independent of its membership
// (Folders), so the owner may change folders without orphaning history.
//
// ID and DataKey are empty on records loaded from the legacy
// workspace-groups.json (which keyed identity off the path set). Migration
// (see migrate.go) assigns them once and writes workspaces.json; until then
// the manager derives the scoped-data key from the folder paths exactly as
// before, so legacy records keep working.
type Workspace struct {
	ID      string   `json:"id,omitempty"`       // stable UUIDv4, assigned once at creation/migration
	Name    string   `json:"name,omitempty"`     // optional human label
	Folders []string `json:"folders"`            // mutable; absolute, clean, sorted, deduped
	DataKey string   `json:"data_key,omitempty"` // stable storage handle under data/<DataKey>

	// MaxParallel, when non-nil, overrides WALLFACER_MAX_PARALLEL for this
	// workspace only. A value of 0 means "unlimited"; negative values are
	// normalized to nil (inherit the env-file default). Pointer so that an
	// absent field in on-disk JSON deserializes to nil rather than 0.
	MaxParallel *int `json:"max_parallel,omitzero"`
	// MaxTestParallel does the same for WALLFACER_MAX_TEST_PARALLEL.
	MaxTestParallel *int `json:"max_test_parallel,omitzero"`
	// MaxTurnsAlone is how many turns in a row a task takes on messages of other
	// tasks before it waits for its person. 0 is no limit, and nil the default.
	MaxTurnsAlone *int `json:"max_turns_alone,omitzero"`

	// Automation toggles are per-workspace so that switching workspaces does
	// not carry an "autoimplement on" state into a workspace the user expected
	// to operate manually. Pointers so that absent fields in on-disk JSON
	// deserialize to nil (meaning "unset, default off"), distinguishable
	// from an explicit false the user saved.
	Autoimplement *bool `json:"autoimplement,omitzero"`
	Autotest      *bool `json:"autotest,omitzero"`
	Autosubmit    *bool `json:"autosubmit,omitzero"`
	Autosync      *bool `json:"autosync,omitzero"`
	Review        *bool `json:"review,omitzero"`
	Repair        *bool `json:"repair,omitzero"`
	Revise        *bool `json:"revise,omitzero"`

	// Shipping is how the work of all repositories gets to its users, and
	// ShippingOf has the choices of those that differ, by folder. ShippingFor says
	// which counts.
	Shipping   shipchoice.Shipping            `json:"shipping,omitzero"`
	ShippingOf map[string]shipchoice.Shipping `json:"shipping_of,omitempty"`

	// Recorded has each commit say who accepted the work, see internal/record.
	Recorded bool `json:"recorded,omitzero"`

	// LookAt names the files whose changes a person looks at before work lands. No
	// automation accepts work that has some.
	LookAt look.Paths `json:"look_at,omitempty"`

	// LinearTeams are the keys of the teams in Linear whose issues a task can start from.
	// Without any, those of all teams of the person are offered.
	LinearTeams []string `json:"linear_teams,omitempty"`

	// Programs are those of the app that a preview starts, in any of the folders.
	Programs []preview.Program `json:"programs,omitempty"`

	// NotesHidden keeps from the agents of the workspace that it has notes.
	NotesHidden bool `json:"notes_hidden,omitzero"`
	// Organization names the one that the workspace belongs to, or is [Personal]. Nothing about
	// it goes to another one. It is empty while nobody has said, which [Manager.Settle] ends,
	// and it stays when this computer leaves the organization: nobody gets the workspace then.
	Organization string `json:"organization,omitempty"`
	// Shown is whether the members of the organization see its tasks.
	Shown bool `json:"shown,omitzero"`
	// TeamBoard is the board of the organization that the workspace shows, and nil for one of
	// the person alone. Nobody is shown the tasks in another way then, so Shown is false.
	TeamBoard *TeamBoard `json:"team_board,omitzero"`

	// CreatedBy is the subject of the person who made the workspace, empty when
	// nobody was signed in. It means the same as store.Task.CreatedBy.
	CreatedBy string `json:"created_by,omitempty"`
	// OrgID records the org context the workspace is scoped to. Empty when
	// the workspace is personal (CreatedBy!="") or legacy (CreatedBy==""
	// and OrgID==""). Mirrors store.Task.OrgID semantics.
	OrgID string `json:"org_id,omitempty"`

	// Dormant marks a workspace recovered from orphaned task history during
	// migration: its DataKey addresses real history but its Folders may be
	// empty or only best-effort recovered. The owner re-points it later.
	Dormant bool `json:"dormant,omitzero"`

	// CreatedAt/UpdatedAt are RFC3339 timestamps for bookkeeping. Empty on
	// legacy records.
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
	// OpenedAt is when the workspace was opened last, in RFC3339 and UTC. It is
	// empty for one that was never opened, or not since this field exists.
	OpenedAt string `json:"opened_at,omitempty"`
}

// Personal is the organization of a workspace that belongs to the person and to no team.
const Personal = "personal"

// A TeamBoard is the board of a team that a workspace shows.
type TeamBoard struct {
	ID string `json:"id"` // at the server of the organization
	// Repositories are those of the board. The folders are checked out from them.
	Repositories []string `json:"repositories"`
}

// Label is what the workspace is called: the name that a person gave it, or those of
// its folders.
func (w Workspace) Label() string {
	if name := strings.TrimSpace(w.Name); name != "" {
		return name
	}
	names := make([]string, 0, len(w.Folders))
	for _, folder := range w.Folders {
		names = append(names, filepath.Base(folder))
	}
	return cmp.Or(strings.Join(names, " + "), "Untitled workspace")
}

// UnmarshalJSON accepts both the current `folders` key and the legacy
// `workspaces` key (used by the pre-redesign workspace-groups.json), so the
// existing on-disk file still loads until migration rewrites it. When both are
// present `folders` wins. Version 0.8 named the organization of a workspace only
// when its members saw the tasks, in `shown_to`.
func (w *Workspace) UnmarshalJSON(data []byte) error {
	type alias Workspace // avoid recursion
	var shadow struct {
		alias
		LegacyWorkspaces []string `json:"workspaces"`
		LegacyShownTo    string   `json:"shown_to"`
	}
	if err := json.Unmarshal(data, &shadow, jsonopt.Read); err != nil {
		return err
	}
	*w = Workspace(shadow.alias)
	if len(w.Folders) == 0 && len(shadow.LegacyWorkspaces) > 0 {
		w.Folders = shadow.LegacyWorkspaces
	}
	if shadow.LegacyShownTo != "" {
		w.Organization, w.Shown = shadow.LegacyShownTo, true
	}
	return nil
}

// workspacesFilePath returns the path to the canonical workspaces.json file.
func workspacesFilePath(configDir string) string {
	return filepath.Join(configDir, "workspaces.json")
}

// legacyGroupsFilePath returns the path to the pre-redesign
// workspace-groups.json file, read as a fallback until migration rewrites it.
func legacyGroupsFilePath(configDir string) string {
	return filepath.Join(configDir, "workspace-groups.json")
}

// fileMu keeps a read of the workspaces and a save apart. A save replaces the
// file, which Windows refuses while the file is open.
var fileMu sync.RWMutex

// LoadGroups reads workspaces from the config directory. It prefers the
// canonical workspaces.json and falls back to the legacy workspace-groups.json
// (whose records the Workspace UnmarshalJSON still understands) so an
// un-migrated install keeps working.
func LoadGroups(configDir string) ([]Workspace, error) {
	raw, err := readGroups(configDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var groups []Workspace
	if err := json.Unmarshal(raw, &groups, jsonopt.Read); err != nil {
		return nil, err
	}
	return NormalizeGroups(groups), nil
}

// readGroups returns what is in the file of the workspaces.
func readGroups(configDir string) ([]byte, error) {
	fileMu.RLock()
	defer fileMu.RUnlock()
	raw, err := wholefile.Read(workspacesFilePath(configDir))
	if errors.Is(err, os.ErrNotExist) {
		return wholefile.Read(legacyGroupsFilePath(configDir))
	}
	return raw, err
}

// SaveGroups writes workspaces to the canonical workspaces.json atomically.
func SaveGroups(configDir string, groups []Workspace) error {
	path := workspacesFilePath(configDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	fileMu.Lock()
	defer fileMu.Unlock()
	return wholefile.WriteJSON(path, NormalizeGroups(groups), 0o644)
}

// NormalizeGroups deduplicates and cleans workspaces.
func NormalizeGroups(groups []Workspace) []Workspace {
	if len(groups) == 0 {
		return nil
	}
	out := make([]Workspace, 0, len(groups))
	seen := map[string]struct{}{}
	for _, group := range groups {
		ws := normalizeGroupPaths(group.Folders)
		// A dormant workspace may legitimately have no folders (recovered
		// history awaiting re-point); it is keyed by ID/DataKey instead.
		if len(ws) == 0 && !group.Dormant {
			continue
		}
		// Deduplicate by stable identity. A workspace with an ID dedupes by ID,
		// so two distinct workspaces may share a folder set without collapsing
		// (the redesign drops the path-set uniqueness constraint). Legacy
		// records that predate IDs still dedupe by folder set, preserving the
		// old behavior until migration assigns IDs.
		dedupKey := group.ID
		if dedupKey == "" {
			dedupKey = "folders:" + GroupKey(ws)
		}
		if _, ok := seen[dedupKey]; ok {
			continue
		}
		seen[dedupKey] = struct{}{}
		normalized := group
		normalized.Folders = ws
		normalized.MaxParallel = sanitizeLimit(group.MaxParallel)
		normalized.MaxTurnsAlone = sanitizeLimit(group.MaxTurnsAlone)
		normalized.MaxTestParallel = sanitizeLimit(group.MaxTestParallel)
		out = append(out, normalized)
	}
	return out
}

// lastOpenedFirst sorts groups by the time each was opened last. Those opened
// within the same second, and those without a time, keep their order, which is
// right for the former because opening a workspace moves it to the front.
func lastOpenedFirst(groups []Workspace) {
	slices.SortStableFunc(groups, func(a, b Workspace) int { return strings.Compare(b.OpenedAt, a.OpenedAt) })
}

// Principal is the minimal identity surface for workspace visibility.
// Matches store.Principal in shape but kept local so the workspace
// package doesn't import the store layer.
type Principal struct {
	Sub   string
	OrgID string
}

// findByID returns the index of the workspace with the given id, or -1.
func findByID(groups []Workspace, id string) int {
	if id == "" {
		return -1
	}
	for i := range groups {
		if groups[i].ID == id {
			return i
		}
	}
	return -1
}

// WorkspacesForPrincipal returns the subset of `groups` that `p` can
// see. Mirrors store.TasksForPrincipal's strict isolation:
//
//	┌─────────────────────────────┬──────────────────────────────────┐
//	│ Caller view                 │ Sees                             │
//	├─────────────────────────────┼──────────────────────────────────┤
//	│ local (nil principal)       │ every workspace                  │
//	│ personal (OrgID == "")      │ own personal + legacy no-owner   │
//	│ org X (OrgID == "X")        │ only OrgID=="X" workspaces        │
//	└─────────────────────────────┴──────────────────────────────────┘
//
// The org view does NOT include personal or legacy workspaces — those
// belong to the user's personal account, not the org. Switching
// into an org should feel like a clean slate, not a merged
// view of private + org data.
func WorkspacesForPrincipal(groups []Workspace, p *Principal) []Workspace {
	if p == nil {
		return groups
	}
	out := make([]Workspace, 0, len(groups))
	for _, g := range groups {
		if p.OrgID != "" {
			if g.OrgID == p.OrgID {
				out = append(out, g)
			}
			continue
		}
		// Personal view.
		if g.OrgID != "" {
			continue
		}
		if g.CreatedBy == "" || g.CreatedBy == p.Sub {
			out = append(out, g)
		}
	}
	return out
}

// TurnsAlone returns how many turns in a row a task takes without its person, or 0
// when there is no limit.
func (w Workspace) TurnsAlone() int {
	if w.MaxTurnsAlone == nil {
		return constants.DefaultTurnsAlone
	}
	return *w.MaxTurnsAlone
}

// sanitizeLimit drops negative override values so downstream callers only
// have to distinguish "nil (inherit default)" from "non-negative override".
func sanitizeLimit(v *int) *int {
	if v == nil {
		return nil
	}
	if *v < 0 {
		return nil
	}
	n := *v
	return &n
}

// normalizeGroupPaths deduplicates, trims whitespace, cleans, and sorts paths.
// Returns nil for empty input.
func normalizeGroupPaths(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	out := make([]string, 0, len(paths))
	seen := map[string]struct{}{}
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		path = filepath.Clean(path)
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		out = append(out, path)
	}
	slices.Sort(out)
	return out
}

// GroupKey returns a canonical, deterministic key for a set of workspace paths.
// Paths must be pre-sorted (as done by normalizeGroupPaths) so that the same
// set of folders always produces the same key regardless of input order.
// The key uses newline as separator because it cannot appear in filesystem paths.
func GroupKey(paths []string) string {
	return strings.Join(paths, "\n")
}
