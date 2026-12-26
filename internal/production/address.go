// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package production

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"
)

const (
	answersIn = 10 * time.Second // is how long an address may take
	redirects = 5
	// downAfter is how many questions in a row have no answer when an address is down.
	// One that is started again misses one.
	downAfter = 2
)

func checkAddress(text string) error {
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || u.User != nil {
		return &FieldError{"address"}
	}
	return nil
}

// address is one that has to answer. It is asked by one at a time.
type address struct {
	Source
	misses int
	first  time.Time   // of the misses in a row
	missed atomic.Bool // the last question had no answer, and it is not known what that means
}

var addresses = &http.Client{
	Timeout: answersIn,
	// Each question is one of a new visitor: a connection that stays open would answer
	// when no new one is taken.
	Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true},
	CheckRedirect: func(_ *http.Request, via []*http.Request) error {
		if len(via) > redirects {
			return fmt.Errorf("it leads on more than %d times", redirects)
		}
		return nil
	},
}

func (a *address) read(ctx context.Context) ([]Fault, error) {
	wrong, err := a.ask(ctx)
	if err != nil {
		return nil, err
	}
	if wrong == "" {
		a.misses = 0
		a.missed.Store(false)
		return nil, nil
	}
	now := time.Now()
	if a.misses == 0 {
		a.first = now
	}
	a.misses++
	a.missed.Store(a.misses < downAfter)
	if a.misses < downAfter {
		return nil, nil
	}
	// Each time that it is down is a fault of its own.
	return []Fault{{ID: "down-" + strconv.FormatInt(a.first.Unix(), 10), Title: wrong, Count: a.misses, First: a.first, Last: now, URL: a.Address}}, nil
}

// try wants an answer at once: an address that never had one is a wrong address.
func (a *address) try(ctx context.Context) ([]Fault, error) {
	wrong, err := a.ask(ctx)
	if wrong != "" {
		of := problem(NoAnswer, "%s", wrong)
		of.Said = wrong
		return nil, of
	}
	return nil, err
}

func (a *address) more(_ context.Context, f Fault) (Fault, error) { return f, nil }

// ask returns what is wrong with the address, in words that a person reads, or "". It fails
// when this computer is as likely to be the reason, for example without a network.
func (a *address) ask(ctx context.Context) (wrong string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.Address, nil)
	if err != nil {
		return "", problem(NoAnswer, "%w", err) // it was checked when it was saved
	}
	req.Header.Set("User-Agent", "wallfacer")
	resp, err := addresses.Do(req)
	if ctx.Err() != nil {
		return "", context.Cause(ctx)
	}
	if err != nil {
		if _, lookup := errors.AsType[*net.DNSError](err); lookup {
			return "", problem(NoAnswer, "%w", err)
		}
		return "It does not answer from this computer: " + reason(err), nil
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10)) // what it says does not matter
	_ = resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		return fmt.Sprintf("It answers with %d %s", resp.StatusCode, http.StatusText(resp.StatusCode)), nil
	}
	return "", nil
}

// reason is the last part of an error, without the address, which stands beside it.
func reason(err error) string {
	if timeout, ok := errors.AsType[net.Error](err); ok && timeout.Timeout() {
		return "no answer within 10 seconds"
	}
	if u, ok := errors.AsType[*url.Error](err); ok {
		err = u.Err
	}
	if op, ok := errors.AsType[*net.OpError](err); ok {
		err = op.Err
	}
	return err.Error()
}
