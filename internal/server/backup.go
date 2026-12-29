// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/backupfile"
	"latere.ai/x/wallfacer/internal/product"
	"latere.ai/x/wallfacer/internal/store/postgres"
)

// ErrNoDatabase is that no database is set, so that a server keeps nothing.
var ErrNoDatabase = errors.New("WALLFACER_DATABASE_URL is not set, and a server keeps nothing without it")

// A Backup is a file with all that a server keeps.
type Backup struct {
	postgres.Saved
	File  string
	Bytes int64
}

// BackupName returns the name of a file for a backup that is made at a time.
func BackupName(at time.Time) string { return backupfile.Name(product.Command+"-server-", at) }

// SaveBackup writes the database of WALLFACER_DATABASE_URL into a file, which must not be
// there. A server can use the database meanwhile. version is that of this program.
func SaveBackup(ctx context.Context, file, version string) (Backup, error) {
	url, err := databaseURL()
	if err != nil {
		return Backup{}, err
	}
	b := Backup{File: file}
	b.Bytes, err = backupfile.Write(file, func(to io.Writer) error {
		b.Saved, err = postgres.Save(ctx, url, version, to)
		return err
	})
	if err != nil {
		return Backup{}, err
	}
	return b, nil
}

// RestoreBackup writes a file of [SaveBackup] into the database of WALLFACER_DATABASE_URL,
// which must have no tables of a server. When it fails, the database is as it was.
func RestoreBackup(ctx context.Context, file string) (postgres.Saved, error) {
	url, err := databaseURL()
	if err != nil {
		return postgres.Saved{}, err
	}
	in, err := os.Open(file)
	if err != nil {
		return postgres.Saved{}, err
	}
	defer func() { _ = in.Close() }() // it was only read
	info, err := in.Stat()
	if err != nil {
		return postgres.Saved{}, err
	}
	return postgres.Restore(ctx, url, in, info.Size())
}

// databaseURL is the direct address: a pooler gives no connection that stays the same.
func databaseURL() (string, error) {
	if url := os.Getenv("WALLFACER_DATABASE_URL"); url != "" {
		return url, nil
	}
	return "", ErrNoDatabase
}
