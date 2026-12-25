// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/sse"
)

const (
	// explorerFileDebounce joins the events of one save, which writes a
	// temporary file and renames it.
	explorerFileDebounce = 150 * time.Millisecond

	// explorerPollInterval is how often a stream looks for changes itself. For a
	// file it is only for the events that a system does not report.
	explorerPollInterval = 3 * time.Second
)

// Events of the two streams.
//
//ts:export FoldersChanged
type foldersChangedEvent struct {
	Paths []string `json:"paths"`
}

//ts:export FileChanged
type fileChangedEvent struct {
	Path string `json:"path"`
}

// ExplorerStream tells the browser which folders have changed: the folders of
// the workspace, and those that ?paths= names, separated by commas, because they
// are open in the list. The browser starts a new stream when it opens another
// one.
//
//	event: connected
//	event: refresh   (data: {"paths": [...]})
func (h *Handler) ExplorerStream(w http.ResponseWriter, r *http.Request) {
	stream, ok := openStream(w, r)
	if !ok {
		return
	}
	// The folders are read again each time, so a workspace that this user can
	// no longer see is not named.
	open := r.URL.Query().Get("paths")
	folders := func(ctx context.Context) []string {
		return slices.Concat(h.visibleWorkspaces(ctx), h.validatedExpandedDirs(ctx, open))
	}
	watch := folderWatch{}
	watch.changed(folders(r.Context()))
	if err := stream.Event("connected", []byte("{}")); err != nil {
		return
	}
	streamChanges(r.Context(), stream, nil, func(ctx context.Context) error {
		if changed := watch.changed(folders(ctx)); len(changed) > 0 {
			return stream.JSON("refresh", foldersChangedEvent{Paths: changed})
		}
		return nil
	})
}

// folderWatch has what was in each folder the last time.
type folderWatch map[string]string

// changed returns the folders whose content is not the one of the last call, and
// forgets the others that it knew.
func (f folderWatch) changed(folders []string) []string {
	last := make(folderWatch, len(folders))
	var changed []string
	for _, folder := range folders {
		if _, seen := last[folder]; seen {
			continue
		}
		last[folder] = folderFingerprint(folder)
		if last[folder] != f[folder] {
			changed = append(changed, folder)
		}
	}
	clear(f)
	maps.Copy(f, last)
	return changed
}

// folderFingerprint stands for the names, sizes and times of what is in a
// folder. It is empty for one that cannot be read.
func folderFingerprint(folder string) string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return ""
	}
	hash := sha256.New()
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue // it was deleted since the folder was read
		}
		_, _ = fmt.Fprintf(hash, "%s:%v:%d:%d;", e.Name(), e.IsDir(), info.Size(), info.ModTime().UnixNano())
	}
	return string(hash.Sum(nil))
}

// maxExpandedDirs bounds how many client-supplied expanded directories the
// stream will fingerprint each tick, so a client cannot drive unbounded stat
// load.
const maxExpandedDirs = 256

// validatedExpandedDirs parses the comma-separated absolute directory paths the
// explorer client reports as expanded and returns those that resolve inside a
// currently-visible workspace, de-duplicated and capped at maxExpandedDirs.
// Paths that escape every visible workspace (or no longer exist) are dropped;
// their parent root or expanded ancestor still catches structural changes.
func (h *Handler) validatedExpandedDirs(ctx context.Context, raw string) []string {
	if raw == "" {
		return nil
	}
	workspaces := h.visibleWorkspaces(ctx)
	seen := make(map[string]bool)
	var out []string
	for p := range strings.SplitSeq(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		for _, ws := range workspaces {
			resolved, err := isWithinWorkspace(p, ws)
			if err != nil {
				continue
			}
			if !seen[resolved] {
				seen[resolved] = true
				out = append(out, resolved)
			}
			break
		}
		if len(out) >= maxExpandedDirs {
			break
		}
	}
	return out
}

// fileFingerprint returns a size:mtime fingerprint of the file at path, or ""
// if it is missing or unreadable. A change in either field (a write replaces
// both via atomic rename) yields a different fingerprint, so equality means
// "no observable content change" — chmod and atime touches are ignored.
func fileFingerprint(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
}

// ExplorerFileStream tells the browser when the file that the query names has
// changed, so that it reads it again.
//
//	event: connected
//	event: changed   (data: {"path": "..."})
func (h *Handler) ExplorerFileStream(w http.ResponseWriter, r *http.Request) {
	path, _, refused := h.findFile(r)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	stream, ok := openStream(w, r)
	if !ok {
		return
	}
	ctx, stop := context.WithCancel(r.Context())
	defer stop()
	events := watchFile(ctx, path.real)
	// The browser reads the file when it hears "connected", so every change
	// after that must differ from this fingerprint.
	last := fileFingerprint(path.real)
	if err := stream.Event("connected", []byte("{}")); err != nil {
		return
	}
	streamChanges(ctx, stream, events, func(context.Context) error {
		now := fileFingerprint(path.real)
		if now == last {
			return nil
		}
		last = now
		return stream.JSON("changed", fileChangedEvent{Path: path.named})
	})
}

// watchFile sends a value after each write to the file, until ctx ends. It
// watches the folder, because a save replaces the file. It returns nil when the
// system cannot watch.
func watchFile(ctx context.Context, path string) <-chan struct{} {
	watcher, err := fsnotify.NewWatcher()
	if err == nil {
		if err = watcher.Add(filepath.Dir(path)); err != nil {
			_ = watcher.Close() // nothing is watched
		}
	}
	if err != nil {
		logger.Handler.Warn("explorer: watch a file; changes are seen later", "path", path, "err", err)
		return nil
	}
	written := make(chan struct{}, 1)
	go func() {
		defer func() { _ = watcher.Close() }()
		var settled <-chan time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-watcher.Events:
				if filepath.Base(event.Name) == filepath.Base(path) {
					settled = time.After(explorerFileDebounce)
				}
			case err := <-watcher.Errors:
				logger.Handler.Warn("explorer: watch a file", "path", path, "err", err)
			case <-settled:
				settled = nil
				select {
				case written <- struct{}{}:
				default: // the last one was not looked at yet
				}
			}
		}
	}()
	return written
}

// streamChanges calls report at regular intervals and on every event, and keeps
// the connection open, until the browser leaves or report fails.
func streamChanges(ctx context.Context, stream *sse.Writer, events <-chan struct{}, report func(context.Context) error) {
	poll := time.NewTicker(explorerPollInterval)
	defer poll.Stop()
	keepalive := time.NewTicker(constants.SSEKeepaliveInterval)
	defer keepalive.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return
		case <-keepalive.C:
			err = stream.Heartbeat()
		case <-poll.C:
			err = report(ctx)
		case <-events:
			err = report(ctx)
		}
		if err != nil {
			return
		}
	}
}
