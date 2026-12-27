// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/teamboard"
)

const (
	// mostBytes is how large the files of a board can be together.
	mostBytes = 1 << 30
	// waitsFor is how long a file is kept that no task names. It comes before the text does.
	waitsFor = 24 * time.Hour
)

// A file goes with the texts that name it. Its content never changes.
type file struct {
	ID      string    `db:"id"`
	Board   string    `db:"board"`
	File    string    `db:"file"`
	Name    string    `db:"name"`
	Size    int64     `db:"size"`
	Type    string    `db:"type"`
	Since   time.Time `db:"since"`
	Content []byte    `db:"content"`
}

// A keptFile is a file without its content, for whoever only wants to know of it.
type keptFile struct {
	ID    string    `db:"id"`
	File  string    `db:"file"`
	Size  int64     `db:"size"`
	Type  string    `db:"type"`
	Since time.Time `db:"since"`
}

func fileID(board, id string) string { return board + "/" + id }

// KeepFile stores a file for a text that is to name it. To do it again changes nothing.
func (b *Boards) KeepFile(ctx context.Context, c Caller, board string, id uuid.UUID, name string, content []byte) (teamboard.File, error) {
	about, err := attachment.Describe(id, name, content)
	if err != nil {
		return teamboard.File{}, err
	}
	// It is no news for those who look at the board before a text names it.
	err = b.change(ctx, c, func(t tx) error {
		if _, err := t.board(ctx, board); err != nil {
			return err
		}
		kept, err := t.sweepFiles(ctx, board)
		if err != nil {
			return err
		}
		together := about.Size
		for _, f := range kept {
			if f.File == id.String() {
				about.Size, about.Type = f.Size, f.Type
				return nil
			}
			together += f.Size
		}
		if together > mostBytes {
			return ErrTooMany
		}
		return files.Put(ctx, t, file{
			ID: fileID(board, id.String()), Board: board, File: id.String(), Name: about.Name, Size: about.Size, Type: about.Type, Since: t.now, Content: content,
		})
	})
	return teamboard.File{File: about}, err
}

// OpenFile returns a file with its content.
func (b *Boards) OpenFile(ctx context.Context, c Caller, board string, id uuid.UUID) (about teamboard.File, content []byte, err error) {
	err = b.view(ctx, c, func(t tx) error {
		if _, err := t.board(ctx, board); err != nil {
			return err
		}
		f, err := files.One(ctx, t, "id", fileID(board, id.String()))
		about.File, content = attachment.File{ID: id, Name: f.Name, Size: f.Size, Type: f.Type}, f.Content
		return err
	})
	return about, content, err
}

// takeFiles has a task name these files and no others.
func (k *task) takeFiles(named []teamboard.File) error {
	k.Files = ""
	if len(named) == 0 {
		return nil
	}
	list, err := json.Marshal(named, jsonopt.Write)
	k.Files = string(list)
	return err
}

func (k *task) files() ([]teamboard.File, error) {
	named := []teamboard.File{}
	if k.Files == "" {
		return named, nil
	}
	if err := json.Unmarshal([]byte(k.Files), &named, jsonopt.Read); err != nil {
		return nil, fmt.Errorf("read the files of a task: %w", err)
	}
	return named, nil
}

// filesOf returns the files of a task, and says which of them are not here.
func (t tx) filesOf(ctx context.Context, k task) ([]teamboard.File, error) {
	named, err := k.files()
	if err != nil || len(named) == 0 {
		return named, err
	}
	kept, err := filesKept.Find(ctx, t, "board", k.Board)
	for i := range named {
		at := slices.IndexFunc(kept, func(f keptFile) bool { return f.File == named[i].ID.String() })
		if named[i].Missing = at < 0; at >= 0 {
			named[i].Size, named[i].Type = kept[at].Size, kept[at].Type
		}
	}
	return named, err
}

// dropFiles removes the files that a task has named before and that no task names now. all
// are those of the board, with the task as it was.
func (t tx) dropFiles(ctx context.Context, all []task, before, now task) error {
	dropped, err := before.files()
	if err != nil {
		return err
	}
	all = append(slices.DeleteFunc(slices.Clone(all), func(k task) bool { return k.ID == now.ID }), now)
	named, err := t.named(all)
	if err != nil {
		return err
	}
	for _, f := range dropped {
		if id := f.ID.String(); !named[id] {
			if err := files.Remove(ctx, t, "id", fileID(now.Board, id)); err != nil {
				return err
			}
		}
	}
	return nil
}

// named returns the IDs of the files that somebody can still see on a board with these tasks.
func (t tx) named(all []task) (map[string]bool, error) {
	named := map[string]bool{}
	for _, k := range all {
		if k.Gone || !t.now.Before(k.Leaves) {
			continue
		}
		list, err := k.files()
		if err != nil {
			return nil, err
		}
		for _, f := range list {
			named[f.ID.String()] = true
		}
	}
	return named, nil
}

// sweepFiles removes the files of a board that nothing names, unless they have come only now,
// and returns the others.
func (t tx) sweepFiles(ctx context.Context, board string) ([]keptFile, error) {
	kept, err := filesKept.Find(ctx, t, "board", board)
	if err != nil || !slices.ContainsFunc(kept, t.isOld) {
		return kept, err
	}
	all, err := tasks.Find(ctx, t, "board", board)
	if err != nil {
		return nil, err
	}
	named, err := t.named(all)
	if err != nil {
		return nil, err
	}
	var stay []keptFile
	for _, f := range kept {
		if named[f.File] || !t.isOld(f) {
			stay = append(stay, f)
		} else if err := files.Remove(ctx, t, "id", f.ID); err != nil {
			return nil, err
		}
	}
	return stay, nil
}

func (t tx) isOld(f keptFile) bool { return t.now.Sub(f.Since) >= waitsFor }
