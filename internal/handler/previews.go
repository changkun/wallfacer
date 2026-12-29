// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

var (
	failProgramName = newFailure(http.StatusUnprocessableEntity, "program_name_invalid",
		"Start the name with a letter and use only letters, digits, spaces, dots and dashes.")
	failProgramTwice = newFailure(http.StatusUnprocessableEntity, "program_name_taken",
		"Two programs have the same name. Rename one of them.")
	failProgramStart = newFailure(http.StatusUnprocessableEntity, "program_without_command",
		"Enter a start command.")
	failProgramFolder = newFailure(http.StatusUnprocessableEntity, "program_folder_invalid",
		"This folder is not in the workspace. Choose another one.")
	failProgramsMany = newFailure(http.StatusUnprocessableEntity, "programs_too_many",
		"An app can have up to "+strconv.Itoa(preview.MostPrograms)+" programs.")
	failPreviewUnknown = newFailure(http.StatusNotFound, "preview_not_found",
		"This preview has ended. Start it again.")
	failPreviewNoPrograms = newFailure(http.StatusConflict, "preview_without_programs",
		"No start command is set for this workspace.")
	failPreviewNoCopy = newFailure(http.StatusConflict, "preview_without_copy",
		"The app's folder is missing in the working copy of this task.")
	failPreviewsMany = newFailure(http.StatusConflict, "previews_too_many",
		"Only "+strconv.Itoa(preview.AtOnce)+" previews can run at the same time. Stop one first.")
	failPreviewsClosed = newFailure(http.StatusConflict, "previews_ended",
		"Wallfacer is shutting down.")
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
	reply.JSON(w, http.StatusOK, foundPrograms{Programs: preview.Find(r.Context(), b.Folders())})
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
		Prepare bool `json:"prepare"` // repeat the hooks that make a working copy ready
	}](w, r)
	if !ok {
		return
	}
	ws := b.record()
	if len(ws.Programs) == 0 {
		fail(w, r, failPreviewNoPrograms, nil)
		return
	}
	app := preview.App{Label: "The folder of " + ws.Label()}
	if task != nil {
		app = preview.App{
			Label: cmp.Or(task.Title, task.ID.String()[:8]),
			Prepare: func(ctx context.Context, out io.Writer) error {
				return b.runner.MakeReady(ctx, task.ID, req.Prepare, out)
			},
		}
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
	reply.JSON(w, http.StatusAccepted, statusAnswer{Status: "starting"})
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
	reply.JSON(w, http.StatusOK, savedResponse{Status: "ok"})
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
