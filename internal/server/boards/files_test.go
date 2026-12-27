// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards_test

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/server/boards"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// file gives the board a file that no task names yet.
func (b *team) file(name, content string) teamboard.File {
	b.Helper()
	f, err := b.KeepFile(b.Context(), b.ada, b.board, uuid.New(), name, []byte(content))
	b.ok(err)
	return f
}

// has is what the board still has of a file, and empty for one that it does not have.
func (b *team) has(f teamboard.File) string {
	b.Helper()
	about, content, err := b.OpenFile(b.Context(), b.bob, b.board, f.ID)
	if err != nil {
		b.is(err, boards.ErrNotFound)
		return ""
	}
	if about.ID != f.ID || about.Size != int64(len(content)) {
		b.Errorf("the file is %+v", about)
	}
	return string(content)
}

// names has a task with this version name files, and no others.
func (b *team) names(id string, version int64, files ...teamboard.File) {
	b.Helper()
	_, err := b.Edit(b.Context(), b.ada, b.board, id, teamboard.TextChange{Text: teamboard.Text{Text: "Look", Files: files}, Version: version})
	b.ok(err)
}

func TestAFileGoesWithATask(t *testing.T) {
	each(t, func(b *team) {
		ctx := b.Context()
		before := b.look(b.bob, 0).Revision
		picture := b.file("../a picture.png", "\x89PNG\r\n\x1a\n")
		if picture.Name != "a picture.png" || picture.Type != "image/png" || picture.Size != 8 || picture.Missing {
			b.Errorf("the file is %+v", picture)
		}
		// A computer that did not hear the answer sends it once more.
		again, err := b.KeepFile(ctx, b.ada, b.board, picture.ID, "other.txt", []byte("text"))
		b.ok(err)
		if again.Type != "image/png" || again.Size != 8 || b.has(picture) != "\x89PNG\r\n\x1a\n" {
			b.Errorf("sent once more, it is %+v", again)
		}
		if now := b.look(b.bob, 0).Revision; now != before {
			b.Errorf("a file that no task names is news: %d, before %d", now, before)
		}

		// What the server says about a file is what it has. The text only names it.
		absent := teamboard.File{File: attachment.File{ID: uuid.New(), Name: "film.mp4", Size: 1 << 40}}
		said := teamboard.File{File: attachment.File{ID: picture.ID, Name: "the picture.png", Type: "text/html", Size: 1}, Missing: true}
		k, err := b.Write(ctx, b.ada, b.board, teamboard.NewTask{Text: teamboard.Text{Text: "As in the picture", Files: []teamboard.File{said, absent}}})
		b.ok(err)
		want := picture
		want.Name = "the picture.png"
		absent.Missing = true
		if got := b.task(k.ID).Wrote.Files; !slices.Equal(got, []teamboard.File{want, absent}) {
			b.Errorf("the task has %+v", got)
		}

		// Another file is another text.
		_, err = b.Edit(ctx, b.bob, b.board, k.ID, teamboard.TextChange{Text: teamboard.Text{Text: "As in the picture", Files: []teamboard.File{picture}}, Version: 1})
		b.ok(err)
		if got := b.happened(k.ID); got != "ada wrote, bob changed" {
			b.Errorf("what happened is %q", got)
		}
	})
}

func TestAFileIsGoneWhenNoTaskNamesIt(t *testing.T) {
	each(t, func(b *team) {
		one, two := b.file("one", "1"), b.file("two", "2")
		first, second := b.write(b.ada, "First"), b.write(b.ada, "Second")
		b.names(first, 1, one, two)
		b.names(second, 1, one)

		b.names(first, 2)
		if b.has(one) != "1" || b.has(two) != "" {
			b.Error("the file of another task is gone, or one of none is there")
		}
		b.ok(b.Withdraw(b.Context(), b.ada, b.board, second))
		if b.has(one) != "" {
			b.Error("the file of a task that was withdrawn is there")
		}

		// The board takes its files along.
		left := b.file("left", "3")
		b.ok(b.TakeDown(b.Context(), b.ada, b.board))
		_, _, err := b.OpenFile(b.Context(), b.ada, b.board, left.ID)
		b.is(err, boards.ErrNotFound)
	})
}

func TestFilesThatNoTaskNamesDoNotStay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newTeam(t, tables.NewMemory())
		named, unnamed, over := b.file("named", "1"), b.file("unnamed", "2"), b.file("over", "3")
		first, second := b.write(b.ada, "First"), b.write(b.ada, "Second")
		b.names(first, 1, named)
		b.names(second, 1, over)
		b.take(b.ada, second)
		b.ok(b.report(b.ada, second, teamboard.Done))

		// comes has another file come, which is when the others are looked through.
		comes := func(after time.Duration) {
			t.Helper()
			for range int(after / (12 * time.Hour)) {
				time.Sleep(12 * time.Hour)
				b.shows(b.ada, "The app", app, secret)
				b.shows(b.bob, "The app", app, secret)
			}
			b.file("another", "4")
		}
		comes(12 * time.Hour)
		if b.has(unnamed) != "2" {
			t.Error("a file is gone before a text could name it")
		}
		comes(12 * time.Hour)
		if b.has(unnamed) != "" || b.has(named) != "1" || b.has(over) != "3" {
			t.Error("after a day, a file that no task names is there or one of a task is not")
		}
		comes(7 * 24 * time.Hour)
		if b.has(over) != "" || b.has(named) != "1" {
			t.Error("the file of a task that has left the board is there, or one of a task is not")
		}
	})
}

func TestABoardHasRoomForSoManyFiles(t *testing.T) {
	b := newTeam(t, tables.NewMemory())
	content := []byte(strings.Repeat("x", attachment.MostBytes))
	add := func(content []byte) error {
		_, err := b.KeepFile(t.Context(), b.ada, b.board, uuid.New(), "x", content)
		return err
	}
	for range (1 << 30) / attachment.MostBytes {
		b.ok(add(content))
	}
	b.is(add(content), boards.ErrTooMany)
	b.ok(add([]byte("x")))
}
