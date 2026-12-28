// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notice

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
)

const (
	// unused is how long nobody has used wallfacer when the person counts as away.
	unused = 2 * time.Minute
	// again is how long a messenger is left alone after it has failed, unless it says
	// how long it wants.
	again = time.Minute
)

// A Messenger takes notices to where the person reads them away from the computer. Those
// that it gets together are one message.
type Messenger interface {
	Send(ctx context.Context, notices []Notice) error
}

// What a messenger says about a notice that it is not to be given again. Any other error
// may pass.
var (
	// ErrNowhere means that there is nobody to take it to, as before one is connected.
	ErrNowhere = errors.New("notice: there is nobody to send it to")
	// ErrRefused means that it is not taken as it is.
	ErrRefused = errors.New("notice: it is not taken")
)

// A Later is the error of a messenger that wants to be asked again after a time.
type Later struct{ After time.Duration }

func (l Later) Error() string { return "asked to wait " + l.After.String() }

// Away sends the person what they have not seen: each notice since which nobody has used
// wallfacer, as soon as nobody has for two minutes. What waits is lost with the server; the
// console shows the same afterwards.
type Away struct {
	by Messenger

	mu      sync.Mutex
	used    time.Time // when somebody was here last
	waiting []Notice
	until   time.Time     // the messenger wants to be left alone until then
	news    chan struct{} // something above has changed
}

// NewAway returns an Away that nobody is told by before [Away.Run].
func NewAway(by Messenger) *Away { return &Away{by: by, news: make(chan struct{}, 1)} }

func (a *Away) take(n Notice) {
	a.change(func() {
		a.waiting = append(a.waiting, n)
		a.waiting = slices.Clone(a.waiting[max(0, len(a.waiting)-pageHolds):])
	})
}

func (a *Away) change(fn func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	fn()
	select {
	case a.news <- struct{}{}:
	default:
	}
}

// Run sends what waits, when it is time, until ctx ends.
func (a *Away) Run(ctx context.Context) {
	for {
		notices, wait := a.due(time.Now())
		if len(notices) > 0 {
			a.send(ctx, notices)
			continue
		}
		var over <-chan time.Time
		if wait > 0 {
			over = time.After(wait)
		}
		select {
		case <-ctx.Done():
			return
		case <-a.news:
		case <-over:
		}
	}
}

// due returns what is to be sent now, or how long that takes. Both are nothing while
// nothing waits. What is too old by now is dropped.
func (a *Away) due(now time.Time) ([]Notice, time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.waiting = slices.DeleteFunc(slices.Clone(a.waiting), func(n Notice) bool { return now.Sub(n.At) >= keepFor })
	if len(a.waiting) == 0 {
		return nil, 0
	}
	at := a.used.Add(unused)
	if a.until.After(at) {
		at = a.until
	}
	if wait := at.Sub(now); wait > 0 {
		return nil, wait
	}
	return a.waiting, 0
}

func (a *Away) send(ctx context.Context, notices []Notice) {
	err := a.by.Send(ctx, notices)
	if err != nil && !errors.Is(err, ErrNowhere) {
		logger.Main.Warn("notice: the person was not told away from this computer", "error", err)
	}
	if err != nil && !errors.Is(err, ErrNowhere) && !errors.Is(err, ErrRefused) {
		wait := again
		if later, ok := errors.AsType[Later](err); ok {
			wait = later.After
		}
		a.change(func() { a.until = time.Now().Add(wait) })
		return
	}
	a.change(func() {
		a.waiting = slices.DeleteFunc(slices.Clone(a.waiting), func(n Notice) bool {
			return slices.ContainsFunc(notices, func(sent Notice) bool { return sent.ID == n.ID })
		})
	})
}
