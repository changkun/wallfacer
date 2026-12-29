// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"log/slog"
	"path/filepath"
	"time"

	"latere.ai/x/pkg/wait"

	"latere.ai/x/wallfacer/internal/pkg/backupfile"
	"latere.ai/x/wallfacer/internal/product"
)

// dailyStart begins the names of the backups that are made each day, and oldDailyStart those
// of earlier versions. Only these are ever deleted.
const (
	dailyStart    = product.Command + "-server-daily-"
	oldDailyStart = product.OldCommand + "-server-daily-"
)

// daily makes a backup each day in a folder. What is in the folder says whether a day has
// one, so that it does not matter which process serves.
type daily struct {
	folder string
	log    *slog.Logger
	save   func(ctx context.Context, file string) error
}

// dailyBackups returns what makes the backups in a folder, or nil when there is none to make.
func dailyBackups(ctx context.Context, log *slog.Logger, folder string, kept storage, version string) func(context.Context) {
	switch {
	case folder == "":
		return nil
	case kept.turns == nil:
		log.ErrorContext(ctx, "there will be no daily backup in the folder of WALLFACER_BACKUP_DIR, because everything is in memory", "folder", folder)
		return nil
	}
	d := daily{folder: folder, log: log, save: func(ctx context.Context, file string) error {
		_, err := SaveBackup(ctx, file, version)
		return err
	}}
	d.check(ctx)
	return d.run
}

// check says at the start what is wrong with the folder. It keeps no server from starting:
// a disk can be connected later.
func (d daily) check(ctx context.Context) {
	if err := backupfile.Try(d.folder); err != nil {
		d.log.ErrorContext(ctx, "there will be no daily backup, because the folder of WALLFACER_BACKUP_DIR cannot be used", "folder", d.folder, "error", err)
	}
}

// run makes the backups until ctx ends.
func (d daily) run(ctx context.Context) {
	for {
		next := backupfile.LookEvery
		if err := d.today(ctx, time.Now()); err != nil && ctx.Err() == nil {
			d.log.ErrorContext(ctx, "there is no daily backup, and the next try is in an hour", "folder", d.folder, "error", err)
			next = backupfile.TryAfter
		}
		if wait.Sleep(ctx, next) != nil {
			return
		}
	}
}

// today makes the backup of a day that has none.
func (d daily) today(ctx context.Context, now time.Time) error {
	done, err := backupfile.HasDay(d.folder, now, dailyStart, oldDailyStart)
	if done || err != nil {
		return err
	}
	file := filepath.Join(d.folder, backupfile.Name(dailyStart, now))
	if err := d.save(ctx, file); err != nil {
		return err
	}
	d.log.InfoContext(ctx, "the daily backup is saved", "file", file)
	if err := backupfile.DeleteOld(d.folder, now, dailyStart, oldDailyStart); err != nil {
		d.log.WarnContext(ctx, "old daily backups are not deleted", "folder", d.folder, "error", err)
	}
	return nil
}
