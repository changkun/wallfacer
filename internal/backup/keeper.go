// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/diskfull"
	"latere.ai/x/wallfacer/internal/pkg/jsonfile"
)

// A Fault is why there is no backup.
//
//ts:export BackupFault
type Fault string

// The faults that the person can do something about, and all others.
const (
	Gone   Fault = "gone"   // the folder is not there, as when its disk is not connected
	Denied Fault = "denied" // nothing can be written into the folder
	Full   Fault = "full"   // the disk is
	Failed Fault = "failed"
)

// FaultOf says what an error of [Write] is about.
func FaultOf(err error) Fault {
	switch {
	case errors.Is(err, ErrNoFolder):
		return Gone
	case errors.Is(err, ErrNoRight):
		return Denied
	case diskfull.Is(err):
		return Full
	}
	return Failed
}

// Settings are what the person has chosen for the backups that a server makes, and how
// the last ones went.
type Settings struct {
	Folder string `json:"folder,omitempty"` // empty until one is chosen
	Daily  bool   `json:"daily"`
	Last   *Made  `json:"last,omitzero"`
	// Fault is why the latest try has failed. It is empty after one that went well.
	Fault    Fault     `json:"fault,omitempty"`
	FailedAt time.Time `json:"failed_at,omitzero"`
	Day      string    `json:"day,omitempty"` // that has its daily backup
}

const (
	// dailyKept is how many daily backups stay.
	dailyKept = 7
	// lookEvery is how often it is looked whether a day has no backup yet.
	lookEvery = time.Minute
	// tryAfter is how long after one that failed the next is tried.
	tryAfter = time.Hour
)

// ErrNotChosen is that there is no folder for the backups.
var ErrNotChosen = errors.New("no folder for backups is chosen")

// A Keeper makes the backups of a server: when the person asks for one, and once a day
// when they want that.
type Keeper struct {
	place   Place
	version string
	failed  func(context.Context, Fault)
	kept    jsonfile.Kept[Settings]
	asked   chan struct{}
	making  atomic.Bool // from the moment one is asked for
}

// NewKeeper returns the keeper of a place. It tells failed once a day that there is no
// daily backup.
func NewKeeper(p Place, version string, failed func(context.Context, Fault)) *Keeper {
	return &Keeper{
		place: p, version: version, failed: failed, asked: make(chan struct{}, 1),
		kept: jsonfile.Kept[Settings]{Path: filepath.Join(p.Config, "backup.json")},
	}
}

// State returns the settings, and whether a backup is being made.
func (k *Keeper) State() (Settings, bool, error) {
	making := k.making.Load() // first, so that one that ends meanwhile is in the settings
	s, err := k.kept.View()
	return s, making, err
}

// Choose has the backups written into a folder from now on.
func (k *Keeper) Choose(folder string) error {
	place, err := k.place.clean()
	if err != nil {
		return err
	}
	if !filepath.IsAbs(folder) {
		return fmt.Errorf("%s: %w", folder, ErrNoFolder)
	}
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return fmt.Errorf("%s: %w", folder, ErrNoFolder)
	}
	if place.holds(folder) {
		return fmt.Errorf("%s: %w", folder, ErrInside)
	}
	try, err := beside(filepath.Join(folder, "wallfacer"))
	if err != nil {
		return err
	}
	if err := errors.Join(try.Close(), os.Remove(try.Name())); err != nil {
		return err
	}
	return k.kept.Change(func(s Settings) (Settings, error) {
		s.Folder = filepath.Clean(folder)
		s.Fault, s.FailedAt = "", time.Time{} // it was about the other folder
		return s, nil
	})
}

// SetDaily turns the daily backups on or off.
func (k *Keeper) SetDaily(on bool) error {
	return k.kept.Change(func(s Settings) (Settings, error) {
		if on && s.Folder == "" {
			return s, ErrNotChosen
		}
		s.Daily = on
		return s, nil
	})
}

// Ask has a backup made now. While one is being made, it is that one.
func (k *Keeper) Ask() error {
	s, err := k.kept.View()
	if err != nil {
		return err
	}
	if s.Folder == "" {
		return ErrNotChosen
	}
	if k.making.CompareAndSwap(false, true) {
		k.asked <- struct{}{}
	}
	return nil
}

// Run makes the backups until ctx ends.
func (k *Keeper) Run(ctx context.Context) {
	tick := time.NewTicker(lookEvery)
	defer tick.Stop()
	var tried time.Time
	for {
		// How long ago the last try was counts also when how it went could not be saved.
		// Else a full disk would be filled again every minute.
		if now := time.Now(); now.Sub(tried) >= tryAfter && k.isDue(now) && k.making.CompareAndSwap(false, true) {
			tried = now
			k.makeOne(ctx, true)
		}
		select {
		case <-ctx.Done():
			return
		case <-k.asked:
			k.makeOne(ctx, false)
		case <-tick.C:
		}
	}
}

func dayOf(t time.Time) string { return t.Format(time.DateOnly) }

func (k *Keeper) isDue(now time.Time) bool {
	s, err := k.kept.View()
	if err != nil {
		logger.Main.Error("backup: the settings cannot be read, so there is no daily backup", "error", err)
		return false
	}
	return s.Daily && s.Day != dayOf(now)
}

func (k *Keeper) makeOne(ctx context.Context, daily bool) {
	defer k.making.Store(false)
	before, err := k.kept.View()
	if err != nil {
		logger.Main.Error("backup: the settings cannot be read", "error", err)
		return
	}
	now := time.Now()
	made, err := Write(ctx, k.place, filepath.Join(before.Folder, FileName(now, daily)), Options{Version: k.version})
	switch {
	case err != nil && ctx.Err() != nil: // The server stops. The next one makes it.
	case err != nil:
		logger.Main.Error("backup: none was made", "folder", before.Folder, "daily", daily, "error", err)
		k.note(func(s *Settings) { s.Fault, s.FailedAt = FaultOf(err), now })
		// Whoever has asked for one is looking.
		if daily && (before.Fault == "" || dayOf(before.FailedAt) != dayOf(now)) {
			k.failed(ctx, FaultOf(err))
		}
	case daily:
		k.note(func(s *Settings) { s.Fault, s.Last, s.Day = "", &made, dayOf(now) })
		deleteOld(before.Folder, now)
	default:
		k.note(func(s *Settings) { s.Fault, s.Last = "", &made })
	}
}

// note keeps how a backup went. The backup is there or not in any case.
func (k *Keeper) note(how func(*Settings)) {
	err := k.kept.Change(func(s Settings) (Settings, error) {
		how(&s)
		return s, nil
	})
	if err != nil {
		logger.Main.Error("backup: how it went could not be saved", "error", err)
	}
}

// FileName returns the name of a backup that is made at a time. The name of the computer
// is in it for two computers that write into one folder.
func FileName(at time.Time, daily bool) string {
	return nameStart(daily) + at.Format("2006-01-02-150405") + ".zip"
}

func nameStart(daily bool) string {
	host, err := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	if host = notInNames.ReplaceAllString(host, "-"); err != nil || host == "" {
		host = "computer"
	}
	if daily {
		return "wallfacer-" + host + "-daily-"
	}
	return "wallfacer-" + host + "-"
}

var (
	notInNames = regexp.MustCompile(`[^A-Za-z0-9-]+`)
	timeInName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-\d{6}\.zip$`)
)

// deleteOld deletes the daily backups of this computer but the latest, and what is left
// of those that a crash has ended.
func deleteOld(folder string, now time.Time) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		logger.Main.Warn("backup: old ones are not deleted", "folder", folder, "error", err)
		return
	}
	var daily, gone []string
	for _, e := range entries { // in the order of their names, and so of their times
		if rest, ok := strings.CutPrefix(e.Name(), nameStart(true)); ok && timeInName.MatchString(rest) {
			daily = append(daily, e.Name())
		}
		if strings.HasPrefix(e.Name(), "."+nameStart(true)) && strings.HasSuffix(e.Name(), partEnding) {
			if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > 24*time.Hour {
				gone = append(gone, e.Name())
			}
		}
	}
	gone = append(gone, daily[:max(0, len(daily)-dailyKept)]...)
	for _, name := range gone {
		if err := os.Remove(filepath.Join(folder, name)); err != nil {
			logger.Main.Warn("backup: an old one is not deleted", "file", name, "error", err)
		}
	}
}
