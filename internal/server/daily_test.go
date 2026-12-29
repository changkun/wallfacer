// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/pkg/backupfile"
	"latere.ai/x/wallfacer/internal/store/postgres"
	"latere.ai/x/wallfacer/internal/store/postgres/postgrestest"
)

// Each day has one, however often the process stops and serves again, and the last seven
// stay. One that fails is tried again after an hour, which the log says each time.
func TestDaily(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		folder := t.TempDir()
		var log bytes.Buffer
		var fails error
		saved := 0
		d := daily{folder: folder, log: slog.New(slog.NewTextHandler(&log, nil)), save: func(_ context.Context, file string) error {
			if fails != nil {
				return fails
			}
			saved++
			return os.WriteFile(file, nil, 0o600)
		}}
		serve := func(while time.Duration) {
			ctx, stop := context.WithTimeout(t.Context(), while)
			defer stop()
			d.run(ctx)
		}
		// The day begins with a backup that the program made under its earlier name.
		earlier := filepath.Join(folder, time.Now().Format("wallfacer-server-daily-2006-01-02-150405.zip"))
		if err := os.WriteFile(earlier, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		serve(time.Hour)
		if saved != 0 {
			t.Error("a day that has a backup got another one")
		}
		if err := os.Remove(earlier); err != nil {
			t.Fatal(err)
		}
		for range 10 {
			serve(time.Hour)
		}
		if saved != 1 {
			t.Errorf("a day has %d backups", saved)
		}
		serve(9 * 24 * time.Hour)
		if left := names(t, folder); saved != 10 || len(left) != 7 || !strings.HasPrefix(left[6], time.Now().Format("neutron-server-daily-2006-01-02-")) {
			t.Errorf("after ten days there were %d, and there are %v", saved, left)
		}
		if strings.Contains(log.String(), "level=ERROR") || strings.Contains(log.String(), "level=WARN") {
			t.Errorf("the log complains: %s", &log)
		}

		log.Reset()
		fails = errors.New("the disk is full")
		serve(24*time.Hour + 150*time.Minute)
		if n := strings.Count(log.String(), "the disk is full"); n < 3 || n > 27 || saved != 10 {
			t.Errorf("it was tried %d times, and there are %d", n, saved)
		}
		fails = nil
		serve(time.Minute)
		if saved != 11 {
			t.Error("it is not made once it is possible")
		}
	})
}

// A folder that is not there is said at the start, and used once it is.
func TestDaily_WithoutItsFolder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		folder := filepath.Join(t.TempDir(), "disk")
		var log bytes.Buffer
		d := daily{folder: folder, log: slog.New(slog.NewTextHandler(&log, nil)), save: func(_ context.Context, file string) error {
			return os.WriteFile(file, nil, 0o600)
		}}
		d.check(t.Context())
		if !strings.Contains(log.String(), "level=ERROR") || !strings.Contains(log.String(), "WALLFACER_BACKUP_DIR") || !strings.Contains(log.String(), backupfile.ErrNoFolder.Error()) {
			t.Errorf("the log says %s", &log)
		}
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { d.run(ctx); close(done) }()
		time.Sleep(time.Minute)
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		time.Sleep(backupfile.TryAfter)
		if left := names(t, folder); len(left) != 1 {
			t.Errorf("there is %v", left)
		}
		stop()
		<-done
	})
}

// Two processes with one folder make one backup, by the one that serves. Nothing goes on
// when it does so no more.
func TestServe_MakesBackupsOnlyWhileItServes(t *testing.T) {
	g, began, ended := newGiven(), make(chan struct{}, 5), make(chan struct{}, 5)
	r := &running{t: t, url: "http://" + freeAddress(t)}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, &http.Server{Addr: strings.TrimPrefix(r.url, "http://")}, g, func(context.Context) (http.Handler, error) { return http.NotFoundHandler(), nil },
			func(ctx context.Context) {
				began <- struct{}{}
				<-ctx.Done()
				ended <- struct{}{}
			})
	}()
	g.asks <- postgres.ErrAnother
	r.ready(http.StatusServiceUnavailable, "another process serves")
	if len(began) != 0 {
		t.Error("it begins before it serves")
	}
	for range 2 {
		g.asks <- nil
		<-began
		g.ends <- postgres.ErrAnother
		g.isBack(t)
		if len(ended) != 1 {
			t.Error("the turn is given back before it has ended")
		}
		<-ended
	}
	g.asks <- nil
	<-began
	stop()
	if err := <-done; err != nil || len(ended) != 1 {
		t.Errorf("the server stops with %v while it goes on: %v", err, len(ended) != 1)
	}
}

func TestDailyBackups(t *testing.T) {
	var log bytes.Buffer
	to := slog.New(slog.NewTextHandler(&log, nil))
	if dailyBackups(t.Context(), to, "", inMemory(), "") != nil || log.Len() != 0 {
		t.Errorf("without a folder there are backups, or a word about them: %s", &log)
	}
	if dailyBackups(t.Context(), to, t.TempDir(), inMemory(), "") != nil || !strings.Contains(log.String(), "level=ERROR") {
		t.Errorf("without a database there are backups, or no word about it: %s", &log)
	}

	t.Setenv("WALLFACER_DATABASE_URL", postgrestest.URL(t))
	t.Setenv("WALLFACER_DATABASE_POOL_URL", "")
	kept, err := openStorage(t.Context(), to, true)
	if err != nil {
		t.Fatal(err)
	}
	defer kept.close()
	folder := t.TempDir()
	log.Reset()
	if dailyBackups(t.Context(), to, filepath.Join(folder, "none"), kept, "") == nil || !strings.Contains(log.String(), backupfile.ErrNoFolder.Error()) {
		t.Errorf("a wrong folder is not said at the start, or it counts for good: %s", &log)
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	each := dailyBackups(t.Context(), slog.New(slog.DiscardHandler), folder, kept, "")
	go func() { each(ctx); close(done) }()
	waittest.For(t, 10*time.Second, func() bool {
		return slices.ContainsFunc(names(t, folder), func(name string) bool { return strings.HasPrefix(name, dailyStart) })
	})
	stop()
	<-done
}
