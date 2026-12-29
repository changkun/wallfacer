// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package newer finds out whether there is a newer release than the program that runs,
// and how to update to it. It asks once a day which release is the newest, and sends
// nothing with the question.
package newer

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/mod/semver"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/schedule"
)

// Releases is where the releases of Wallfacer are.
const Releases = "https://github.com/changkun/wallfacer/releases"

const (
	every    = 24 * time.Hour
	patience = 30 * time.Second
)

// A Release is one that is newer than the program that runs.
//
//ts:export NewerRelease
type Release struct {
	Version string `json:"version"` // such as 0.9.0
	Page    string `json:"page"`    // where it says what is new
	// Command updates the program that runs. It is absent where the installer cannot do that.
	Command string `json:"command,omitempty"`
}

// A Looker looks for a newer release for as long as it is told to. The zero value never
// finds one.
type Looker struct {
	releases string
	version  string // as a tag: with a v
	program  string

	mu      sync.Mutex
	stop    context.CancelFunc // nil while it does not look
	looking sync.WaitGroup
	found   atomic.Pointer[Release]
}

// NewLooker returns a Looker that compares the newest of the releases at an address with
// the version of the program at a path. Without a version, as in a development build, it
// never asks.
func NewLooker(releases, version, program string) *Looker {
	return &Looker{releases: releases, version: "v" + strings.TrimPrefix(version, "v"), program: program}
}

// Look begins to look, at once and then every day, or stops to and forgets what was found.
func (l *Looker) Look(on bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case on && l.stop == nil && semver.IsValid(l.version):
		ctx, stop := context.WithCancel(context.Background())
		l.stop = stop
		l.looking.Go(func() { l.follow(ctx) })
	case !on && l.stop != nil:
		l.stop()
		l.stop = nil
		l.looking.Wait() // else a late answer would be kept
		l.found.Store(nil)
	}
}

// Newer returns the release that is newer than the program, or nil when none is known.
func (l *Looker) Newer() *Release { return l.found.Load() }

func (l *Looker) follow(ctx context.Context) {
	for {
		newest, err := l.newest(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			logger.Main.Info("whether there is a newer release is not known; it is looked up again tomorrow", "reason", err)
		default:
			l.found.Store(l.compared(newest))
		}
		due := make(chan struct{})
		timer := schedule.Clock{}.AfterFunc(every, func() { close(due) })
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-due:
		}
	}
}

// asking has a transport of its own because the usual ones put the headers of a trace into
// each request. Nothing keeps a connection that is used once a day.
var asking = &http.Client{
	Timeout:       patience,
	Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// newest returns the tag of the newest release. As install.sh does, it asks for the address
// that leads to its page: the API of GitHub refuses after 60 requests an hour from one
// network.
func (l *Looker) newest(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, l.releases+"/latest", nil)
	if err != nil {
		return "", fmt.Errorf("ask for the newest release: %w", err)
	}
	req.Header.Set("User-Agent", "wallfacer")
	resp, err := asking.Do(req)
	if err != nil {
		return "", fmt.Errorf("ask for the newest release: %w", err)
	}
	_ = resp.Body.Close() // the answer to a HEAD has none
	to := resp.Header.Get("Location")
	_, tag, ok := strings.Cut(to, "/releases/tag/")
	if !ok {
		return "", fmt.Errorf("ask for the newest release: the answer is %s and leads to %q", resp.Status, to)
	}
	return tag, nil
}

// compared returns the release of a tag when it is newer than the program, and nil for any
// other. A tag that is no version counts as older than all that are one.
func (l *Looker) compared(tag string) *Release {
	if semver.Prerelease(tag) != "" || semver.Compare(tag, l.version) <= 0 {
		return nil
	}
	return &Release{
		Version: strings.TrimPrefix(tag, "v"),
		Page:    l.releases + "/tag/" + tag,
		Command: updateCommand(l.program),
	}
}
