// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/sse"
)

// explorerPollInterval is how often a stream looks for changes itself. For a
// file it is only for the events that a system does not report.
const explorerPollInterval = 3 * time.Second

// Events of the two streams.
//
//ts:export FoldersChanged
type foldersChangedEvent struct {
	Paths []string `json:"paths"`
}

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
func (b *Board) ExplorerStream(w http.ResponseWriter, r *http.Request) {
	stream, ok := openStream(w, r)
	if !ok {
		return
	}
	changed := b.FolderChanges(r.URL.Query().Get("paths"))
	changed()
	if err := stream.Event("connected", []byte("{}")); err != nil {
		return
	}
	streamChanges(r.Context(), stream, nil, func(context.Context) error {
		if folders := changed(); len(folders) > 0 {
			return stream.JSON("refresh", foldersChangedEvent{Paths: folders})
		}
		return nil
	})
}

// fileFingerprint returns a size:mtime fingerprint of a file, or ""
// if it is missing or unreadable. A change in either field (a write replaces
// both via atomic rename) yields a different fingerprint, so equality means
// "no observable content change" — chmod and atime touches are ignored.
func fileFingerprint(in fs.FS, name string) string {
	info, err := fs.Stat(in, name)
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
func (b *Board) ExplorerFileStream(w http.ResponseWriter, r *http.Request) {
	path, _, refused := b.findFile(r)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	stream, ok := openStream(w, r)
	if !ok {
		return
	}
	ctx, stop := context.WithCancel(r.Context())
	defer stop()
	events, err := path.Files.Watch(ctx, path.Name)
	if err != nil {
		logger.Handler.Warn("explorer: watch a file; changes are seen later", "path", path.Real(), "err", err)
	}
	// The browser reads the file when it hears "connected", so every change
	// after that must differ from this fingerprint.
	last := fileFingerprint(path.Files, path.Name)
	if err := stream.Event("connected", []byte("{}")); err != nil {
		return
	}
	streamChanges(ctx, stream, events, func(context.Context) error {
		now := fileFingerprint(path.Files, path.Name)
		if now == last {
			return nil
		}
		last = now
		return stream.JSON("changed", fileChangedEvent{Path: path.Named})
	})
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
