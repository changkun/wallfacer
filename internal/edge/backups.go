// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/backupfile"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/workspace"
)

var (
	failBackupNotRead = failure.New(http.StatusInternalServerError, "backup_not_read",
		"The backup settings could not be read. See the server log.")
	failBackupNotSaved = failure.New(http.StatusInternalServerError, "backup_not_saved",
		"The backup settings could not be saved. See the server log.")
	failBackupNoFolder = failure.New(http.StatusUnprocessableEntity, "backup_no_folder",
		"This folder does not exist on the computer that runs Wallfacer.")
	failBackupNoRight = failure.New(http.StatusUnprocessableEntity, "backup_no_right",
		"Wallfacer has no write access to this folder. Change its permissions or choose another one.")
	failBackupInside = failure.New(http.StatusUnprocessableEntity, "backup_inside",
		"This folder is part of the backup. Choose one outside of it.")
	failBackupNotChosen = failure.New(http.StatusConflict, "backup_not_chosen",
		"Choose a backup folder first.")
)

// noBackup is what the person is told when there is no daily backup.
var noBackup = map[backup.Fault]string{
	backup.Gone:   "Backup folder not found. Connect its disk, or choose another folder",
	backup.Denied: "No write access to the backup folder",
	backup.Full:   "The disk is full",
	backup.Failed: "See the server log",
}

// tellNoBackup tells the person that they have no backup of this day.
func (a agenda) tellNoBackup(ctx context.Context, fault backup.Fault) {
	a.crier.Say(ctx, notice.Notice{Title: "The daily backup failed", Text: noBackup[fault], Path: "/settings?tab=backup"})
}

// backupRoutes answers the console about the backups of this server.
type backupRoutes struct {
	keeper   *backup.Keeper
	commands Commands
}

// backupSettings is what is chosen, and how the last ones went.
//
//ts:export BackupSettings
type backupSettings struct {
	Folder string       `json:"folder"` // empty until one is chosen
	Daily  bool         `json:"daily"`
	Making bool         `json:"making"` // one, now
	Last   *backup.Made `json:"last,omitzero"`
	// Fault is why the latest try has failed. It is absent after one that went well.
	Fault    backup.Fault `json:"fault,omitempty"`
	FailedAt time.Time    `json:"failed_at,omitzero"`
	// Restore is the command that puts the last one back, or one that the person names.
	Restore string `json:"restore"`
}

// GetBackup handles GET /api/backup. The console asks again while one is being made.
func (b backupRoutes) GetBackup(w http.ResponseWriter, r *http.Request) {
	s, making, err := b.keeper.State()
	if err != nil {
		failBackupNotRead.Answer(w, r, err)
		return
	}
	now := backupSettings{
		Folder: s.Folder, Daily: s.Daily, Making: making, Last: s.Last, Fault: s.Fault, FailedAt: s.FailedAt,
	}
	if b.commands != nil {
		var last string
		if s.Last != nil {
			last = s.Last.File
		}
		now.Restore = b.commands.Restore(last)
	}
	reply.JSON(w, http.StatusOK, now)
}

// UpdateBackup handles PATCH /api/backup.
func (b backupRoutes) UpdateBackup(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[struct {
		Folder *string `json:"folder"`
		Daily  *bool   `json:"daily"`
	}](w, r)
	if !ok {
		return
	}
	var err error
	if req.Folder != nil {
		err = b.keeper.Choose(workspace.FromHome(strings.TrimSpace(*req.Folder)))
	}
	if err == nil && req.Daily != nil {
		err = b.keeper.SetDaily(*req.Daily)
	}
	b.answer(w, r, err)
}

// MakeBackup handles POST /api/backup.
func (b backupRoutes) MakeBackup(w http.ResponseWriter, r *http.Request) {
	b.answer(w, r, b.keeper.Ask())
}

// answer answers a request that changes something with what there is afterwards.
func (b backupRoutes) answer(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case err == nil:
		b.GetBackup(w, r)
	case errors.Is(err, backupfile.ErrNoFolder):
		failBackupNoFolder.Answer(w, r, err)
	case errors.Is(err, backupfile.ErrNoRight):
		failBackupNoRight.Answer(w, r, err)
	case errors.Is(err, backup.ErrInside):
		failBackupInside.Answer(w, r, err)
	case errors.Is(err, backup.ErrNotChosen):
		failBackupNotChosen.Answer(w, r, err)
	default:
		failBackupNotSaved.Answer(w, r, err)
	}
}
