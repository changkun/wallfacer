// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package specplace says where the specs of a workspace folder are: in a folder of it, or in the
// data of the app. Nothing else decides that, and [spec.Place] finds a spec where it says.
//
// A repository that has a folder "specs" is left as it is, and one without gets none unless a
// person asks for it. The specs of the app are one directory for each repository, with a git
// repository of their own around it. So an earlier version can be had back as in a repository,
// by the same code, and the repository of the person hears nothing of it.
//
// The design is in specs/shared/spec-location.md.
package specplace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/spec"
)

const (
	// dirName is the folder of the app with the specs of all repositories.
	dirName = "specs"
	// recordName is the file that says of which repository the specs beside it are.
	recordName = "folder.json"
)

// A Keeper knows where the specs of every folder are, and has those that are in the app. All
// methods can be called at the same time.
type Keeper struct {
	dir string

	mu sync.Mutex // held while the records are read, because reading can correct one
	// first has the first commit of folders, for which git reads the whole history.
	first map[string]string
}

// New returns the keeper of the specs in the folder of the app.
func New(configDir string) *Keeper {
	return &Keeper{dir: filepath.Join(configDir, dirName), first: map[string]string{}}
}

// Of returns where the specs of a folder are. It makes nothing.
//
// Specs that are there are never hidden by a folder that somebody else has added, nor by a
// choice for all repositories: those come after the specs in the app.
func (k *Keeper) Of(folder string, c Choices) spec.Place {
	if c.Own != nil && c.Own.Folder != "" {
		return spec.In(folder, c.Own.Folder)
	}
	app := k.InApp(folder)
	switch usual := spec.In(folder, spec.Usual); {
	case c.Own != nil, app.HasFiles():
		return app
	case isFolder(usual.Dir):
		return usual
	case c.Workspace.Folder != "":
		return spec.In(folder, c.Workspace.Folder)
	default:
		return app
	}
}

// InApp returns the place of a folder in the app, whether or not it has something.
func (k *Keeper) InApp(folder string) spec.Place {
	k.mu.Lock()
	defer k.mu.Unlock()
	return placeIn(folder, k.rootOf(folder))
}

func placeIn(folder, root string) spec.Place {
	return spec.Place{Folder: folder, Dir: filepath.Join(root, spec.Usual)}
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// isMine reports whether a place is in the app.
func (k *Keeper) isMine(p spec.Place) bool {
	rel, err := filepath.Rel(k.dir, p.Dir)
	return err == nil && filepath.IsLocal(rel)
}

// Ready makes a place ready for somebody to write specs into it. Only one in the app needs
// anything: its directory, and the repository with its versions.
func (k *Keeper) Ready(ctx context.Context, p spec.Place) error {
	if !k.isMine(p) {
		return nil
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	root := filepath.Dir(p.Dir)
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		return fmt.Errorf("make the folder for the specs of %s: %w", p.Folder, err)
	}
	record := filepath.Join(root, recordName)
	if _, err := os.Stat(record); errors.Is(err, fs.ErrNotExist) {
		if err := wholefile.WriteJSONSync(record, repository{Folder: p.Folder, First: k.firstCommit(p.Folder)}, 0o644); err != nil {
			return fmt.Errorf("write down whose specs are in %s: %w", root, err)
		}
	}
	return keepVersions(ctx, root)
}

// Forget deletes what the app has of a folder, with all versions.
func (k *Keeper) Forget(folder string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	return os.RemoveAll(k.rootOf(folder))
}

// --- Whose specs are in which directory ---

// A repository is what is known of the folder whose specs are in a directory.
type repository struct {
	Folder string `json:"folder"`
	// First is the first commit. By it a repository is known that lies elsewhere now.
	First string `json:"first_commit,omitzero"`
}

// rootOf returns the directory of a folder in the app, which need not be there. One whose
// repository has moved to the folder belongs to it from now on. The caller holds mu.
func (k *Keeper) rootOf(folder string) string {
	known := k.known()
	var moved []string
	for root, r := range known {
		if r.Folder == folder {
			return root
		}
		if k.hasMoved(r, folder) {
			moved = append(moved, root)
		}
	}
	if len(moved) == 1 { // of two copies, nobody can say which one it was
		root := moved[0]
		if err := wholefile.WriteJSONSync(filepath.Join(root, recordName), repository{Folder: folder, First: known[root].First}, 0o644); err != nil {
			slog.Warn("specs: the repository has moved, which is not written down", "from", known[root].Folder, "to", folder, "error", err)
		}
		return root
	}
	name := filepath.Base(folder) + "-" + shortHash(folder)
	root := filepath.Join(k.dir, name)
	for n := 2; known[root].Folder != ""; n++ { // another repository was here before
		root = filepath.Join(k.dir, name+"-"+strconv.Itoa(n))
	}
	return root
}

func shortHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:4])
}

// known returns the repositories that have a directory in the app, by it.
func (k *Keeper) known() map[string]repository {
	known := map[string]repository{}
	records, err := filepath.Glob(filepath.Join(literal(k.dir), "*", recordName))
	if err != nil {
		slog.Error("specs: look for those in the app", "error", err)
	}
	for _, record := range records {
		var r repository
		data, err := wholefile.Read(record)
		if err == nil {
			err = json.Unmarshal(data, &r, jsonopt.Read)
		}
		if err != nil {
			slog.Warn("specs: nobody can say whose these are", "file", record, "error", err)
			continue
		}
		known[filepath.Dir(record)] = r
	}
	return known
}

// literal writes a path so that a pattern takes it as it is.
func literal(path string) string {
	if filepath.Separator == '\\' { // a pattern knows no other escape there, and few paths need one
		return path
	}
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(path)
}

// hasMoved reports whether a folder is the repository that was in another place before: nothing
// is there now, and it begins with the same commit, or neither has one and both have one name.
func (k *Keeper) hasMoved(r repository, folder string) bool {
	if _, err := os.Stat(r.Folder); !errors.Is(err, fs.ErrNotExist) || !isFolder(folder) {
		return false
	}
	first := k.firstCommit(folder)
	return first == r.First && (first != "" || filepath.Base(folder) == filepath.Base(r.Folder))
}

// firstCommit returns the commit with which the history of a folder begins, or "" when it has
// none. The caller holds mu.
func (k *Keeper) firstCommit(folder string) string {
	if first := k.first[folder]; first != "" {
		return first
	}
	if gitfolder.InNone(folder) {
		return ""
	}
	out, err := cmdexec.Git(folder, "rev-list", "--max-parents=0", "HEAD").Output()
	if err != nil {
		return "" // there is no commit yet
	}
	roots := strings.Fields(out) // several when histories were joined, the oldest last
	if len(roots) == 0 {
		return ""
	}
	k.first[folder] = roots[len(roots)-1]
	return k.first[folder]
}

// --- Versions ---

// settings keep what a person has set for their own repositories away from this one: a hook or a
// key that asks for a password would end every change of a spec. The name is for a person who has
// none. A backup has no empty directories, and git needs those that packing leaves empty.
const settings = `[user]
	name = Specs
	email = specs@localhost
[core]
	hooksPath = none
	autocrlf = false
	excludesFile =
[commit]
	gpgSign = false
[gc]
	auto = 0
[maintenance]
	auto = false
`

// keepVersions makes a directory a repository, unless it is one.
func keepVersions(ctx context.Context, root string) error {
	if gitref.HasCommit(root) && gitfolder.IsTop(ctx, root) {
		return nil
	}
	if out, err := cmdexec.Git(root, "init", "--quiet", "--template=").WithContext(ctx).Combined(); err != nil {
		return fmt.Errorf("keep versions of the specs in %s: git init: %w: %s", root, err, out)
	}
	if err := set(filepath.Join(root, ".git", "config")); err != nil {
		return fmt.Errorf("keep versions of the specs in %s: %w", root, err)
	}
	if out, err := cmdexec.Git(root, "commit", "--quiet", "--allow-empty", "--message", "specs: none yet").WithContext(ctx).Combined(); err != nil {
		return fmt.Errorf("keep versions of the specs in %s: git commit: %w: %s", root, err, out)
	}
	return nil
}

// set writes all settings at once, because a start of git for each takes longer than the rest.
func set(config string) error {
	made, err := os.ReadFile(config)
	if err != nil {
		return err
	}
	return wholefile.Write(config, append(made, settings...), 0o644)
}
