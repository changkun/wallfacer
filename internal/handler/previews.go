// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

var (
	failProgramName = failure.New(failure.Unprocessable, "program_name_invalid",
		"Start the name with a letter and use only letters, digits, spaces, dots and dashes.")
	failProgramTwice = failure.New(failure.Unprocessable, "program_name_taken",
		"Two programs have the same name. Rename one of them.")
	failProgramStart = failure.New(failure.Unprocessable, "program_without_command",
		"Enter a start command.")
	failProgramFolder = failure.New(failure.Unprocessable, "program_folder_invalid",
		"This folder is not in the workspace. Choose another one.")
	failProgramsMany = failure.New(failure.Unprocessable, "programs_too_many",
		fmt.Sprintf("An app can have up to %d programs.", preview.MostPrograms))
	failPreviewUnknown = failure.New(failure.NotFound, "preview_not_found",
		"This preview has ended. Start it again.")
	failPreviewNoPrograms = failure.New(failure.Conflict, "preview_without_programs",
		"No start command is set for this workspace.")
	failPreviewNoCopy = failure.New(failure.Conflict, "preview_without_copy",
		"The app's folder is missing in the working copy of this task.")
	failPreviewsMany = failure.New(failure.Conflict, "previews_too_many",
		fmt.Sprintf("Only %d previews can run at the same time. Stop one first.", preview.AtOnce))
	failPreviewsClosed = failure.New(failure.Conflict, "previews_ended",
		"Wallfacer is shutting down.")
)

// programFailure says what is wrong with a program of a workspace.
func programFailure(err *preview.ProgramError) failure.Failure {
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
	key = preview.Key{Workspace: b.ID(), Of: r.PathValue("of")}
	if key.Of == preview.Folder {
		return key, nil, true
	}
	id, err := uuid.Parse(key.Of)
	if err != nil {
		fail(w, r, core.FailInvalidID, err)
		return key, nil, false
	}
	found, ok := b.Store.FindTask(r.Context(), id)
	if !ok {
		fail(w, r, core.FailTaskNotFound, nil)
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
	ws := b.Record()
	if len(ws.Programs) == 0 {
		fail(w, r, failPreviewNoPrograms, nil)
		return
	}
	app := preview.App{Label: "The folder of " + ws.Label()}
	if task != nil {
		app = preview.App{
			Label: task.Label(),
			Prepare: func(ctx context.Context, out io.Writer) error {
				return b.Runner.MakeReady(ctx, task.ID, req.Prepare, out)
			},
		}
		release, err := b.Runner.UseFiles(&task.Task)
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
	err := b.Runner.Previews().Start(key, app) //nolint:contextcheck // the app outlives the request that starts it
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
	b.Runner.Previews().Stop(key) // one that has ended is stopped as well
	reply.JSON(w, http.StatusOK, savedResponse{Status: "ok"})
}

// PreviewOutput sends what a program prints until it ends or the client goes.
func (b *Board) PreviewOutput(w http.ResponseWriter, r *http.Request) {
	key, _, ok := b.previewKey(w, r)
	if !ok {
		return
	}
	output, ok := b.Runner.Previews().Output(key, r.URL.Query().Get("program"))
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

// sendPreviews sends the previews of the workspace unless the client knows them.
func (s *boardStream) sendPreviews() error {
	now := s.Runner.Previews().Of(s.ID())
	if s.apps != nil && reflect.DeepEqual(s.apps, now) {
		return nil
	}
	s.apps = now
	return s.out.JSON("previews", now)
}
