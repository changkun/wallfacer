// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

var (
	failProgramName = newFailure(http.StatusUnprocessableEntity, "program_name_invalid",
		"A program needs a name that begins with a letter, such as web. It can have digits, spaces, dots and dashes.")
	failProgramTwice = newFailure(http.StatusUnprocessableEntity, "program_name_taken",
		"Two programs have the same name. Give each one its own.")
	failProgramStart = newFailure(http.StatusUnprocessableEntity, "program_without_command",
		"Enter the command that starts the program.")
	failProgramFolder = newFailure(http.StatusUnprocessableEntity, "program_folder_invalid",
		"A program runs in a folder of the workspace, or in one below it. Choose another folder.")
	failProgramsMany = newFailure(http.StatusUnprocessableEntity, "programs_too_many",
		"An app can have "+strconv.Itoa(preview.MostPrograms)+" programs at most. Remove some of them.")
	failPreviewUnknown = newFailure(http.StatusNotFound, "preview_not_found",
		"This preview has ended. Start it again.")
	failPreviewNoPrograms = newFailure(http.StatusConflict, "preview_without_programs",
		"Nobody has said yet how the app of this workspace starts.")
	failPreviewNoCopy = newFailure(http.StatusConflict, "preview_without_copy",
		"The working copy of this task is not there any more, or does not have the folder of a program.")
	failPreviewsMany = newFailure(http.StatusConflict, "previews_too_many",
		"Only "+strconv.Itoa(preview.AtOnce)+" previews can run at the same time. Stop one of the others first.")
	failPreviewsClosed = newFailure(http.StatusConflict, "previews_ended",
		"Wallfacer is stopping, so no preview starts any more.")
)

// programFailure says what is wrong with a program of a workspace.
func programFailure(err *preview.ProgramError) failure {
	switch {
	case errors.Is(err, preview.ErrTwice):
		return failProgramTwice
	case errors.Is(err, preview.ErrStart):
		return failProgramStart
	case errors.Is(err, preview.ErrWithin), errors.Is(err, workspace.ErrFolderNotOf):
		return failProgramFolder
	default:
		return failProgramName
	}
}

// foundPrograms has the programs that the repositories of a workspace say they have.
//
//ts:export FoundPrograms
type foundPrograms struct {
	Programs []preview.Found `json:"programs"`
}

// FindPrograms answers with how the repositories of the workspace say that they start.
func (b *Board) FindPrograms(w http.ResponseWriter, r *http.Request) {
	httpjson.Write(w, http.StatusOK, foundPrograms{Programs: preview.Find(r.Context(), b.Folders())})
}

// previewKey returns the preview that a request is about. It answers the request when it
// returns false. task is nil for the folders as they are.
func (b *Board) previewKey(w http.ResponseWriter, r *http.Request) (key preview.Key, task *store.TaskRecord, ok bool) {
	key = preview.Key{Workspace: b.id, Of: r.PathValue("of")}
	if key.Of == preview.Folder {
		return key, nil, true
	}
	id, err := uuid.Parse(key.Of)
	if err != nil {
		fail(w, r, failInvalidID, err)
		return key, nil, false
	}
	found, ok := b.store.FindTask(r.Context(), principalFromRequest(r), id)
	if !ok {
		fail(w, r, failTaskNotFound, nil)
		return key, nil, false
	}
	key.Of = id.String() // a UUID can be written in several ways
	return key, &found, true
}

// StartPreview starts the programs of the workspace in the copies of a task, or in the
// folders as they are. It answers before they run.
func (b *Board) StartPreview(w http.ResponseWriter, r *http.Request) {
	key, task, ok := b.previewKey(w, r)
	if !ok {
		return
	}
	req, ok := decodeBody[struct {
		Prepare bool `json:"prepare"` // repeat the commands before the first start
	}](w, r)
	if !ok {
		return
	}
	ws := b.record()
	if len(ws.Programs) == 0 {
		fail(w, r, failPreviewNoPrograms, nil)
		return
	}
	app := preview.App{Label: "The folder of " + cmp.Or(ws.Name, filepath.Base(ws.Folders[0])), Prepare: preview.PrepareNever}
	if task != nil {
		app = preview.App{Label: cmp.Or(task.Title, task.ID.String()[:8]), Prepare: preview.PrepareOnce}
	}
	if req.Prepare {
		app.Prepare = preview.PrepareAgain
	}
	if task != nil {
		release, err := b.runner.UseFiles(&task.Task)
		if err != nil {
			fail(w, r, failPreviewNoCopy, err)
			return
		}
		defer release() // from then on the preview counts as their user
	}
	for _, p := range ws.Programs {
		root := p.Folder
		if task != nil {
			root = runner.CopyOf(p.Folder, task.WorktreePaths)
		}
		if err := isFolder(root); err != nil {
			fail(w, r, failPreviewNoCopy, fmt.Errorf("the folder of %s: %w", p.Name, err))
			return
		}
		app.Programs = append(app.Programs, p.In(root))
	}
	err := b.runner.Previews().Start(key, app) //nolint:contextcheck // the app outlives the request that starts it
	if full, ok := errors.AsType[*preview.FullError](err); ok {
		failWith(w, r, failPreviewsMany, err, map[string]any{"running": full.Running})
		return
	}
	if err != nil {
		fail(w, r, failPreviewsClosed, err)
		return
	}
	httpjson.Write(w, http.StatusAccepted, statusAnswer{Status: "starting"})
}

func isFolder(path string) error {
	if path == "" {
		return errors.New("the task has no copy of it")
	}
	info, err := os.Stat(path)
	if err == nil && !info.IsDir() {
		return fmt.Errorf("%s is a file", path)
	}
	return err
}

// StopPreview ends a preview. The answer comes when nothing of it runs any more.
func (b *Board) StopPreview(w http.ResponseWriter, r *http.Request) {
	key, _, ok := b.previewKey(w, r)
	if !ok {
		return
	}
	b.runner.Previews().Stop(key) // one that has ended is stopped as well
	httpjson.Write(w, http.StatusOK, savedResponse{Status: "ok"})
}

// PreviewOutput sends what a program prints until it ends or the client goes.
func (b *Board) PreviewOutput(w http.ResponseWriter, r *http.Request) {
	key, _, ok := b.previewKey(w, r)
	if !ok {
		return
	}
	output, ok := b.runner.Previews().Output(key, r.URL.Query().Get("program"))
	if !ok {
		fail(w, r, failPreviewUnknown, nil)
		return
	}
	flusher, ok := openTextStream(w, r)
	if !ok {
		return
	}
	flusher.Flush()
	for {
		text, err := output.ReadChunk(r.Context())
		if err != nil {
			return // the program has ended, or the client has gone
		}
		if _, err := w.Write(text); err != nil {
			return
		}
		flusher.Flush()
	}
}

// sendPreviews sends the previews of the workspace unless the client knows them. Those of
// tasks that the viewer may not see are left out.
func (s *boardStream) sendPreviews(ctx context.Context) error {
	now := slices.DeleteFunc(s.runner.Previews().Of(s.id), func(p preview.State) bool {
		id, err := uuid.Parse(p.Of)
		if err != nil {
			return false // that of the folders
		}
		_, sees := s.store.FindTask(ctx, s.viewer, id)
		return !sees
	})
	if s.apps != nil && reflect.DeepEqual(s.apps, now) {
		return nil
	}
	s.apps = now
	return s.out.JSON("previews", now)
}
