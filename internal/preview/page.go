// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package preview

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// look is how often is tried whether a page answers.
	look = 200 * time.Millisecond
	// patience is how long a program may take before it counts as one without a page. It
	// is looked for further.
	patience = 20 * time.Second
	// firstPage is how long the first answer may take: many build the page for it.
	firstPage = time.Minute
	// rest is the time until something is asked again that did not answer as a page does.
	rest = 5 * time.Second
)

// findPage looks for the page of a program until it has it or ctx ends. The page is at the
// port that the program was given, or else at an address that it prints.
func (p *Previews) findPage(ctx context.Context, prog *program) {
	begin, last, times := time.Now(), "", 0
	asked := map[string]time.Time{} // what has no page, or none yet
	tick := time.NewTicker(look)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if time.Since(begin) > patience {
			p.change(prog, func(s *ProgramState) { s.Phase = Running })
		}
		address, own := p.listening(ctx, prog, func(address string) bool { return time.Since(asked[address]) < rest })
		if address != last {
			last, times = address, 0
		}
		times++
		// A program prints its address right after it listens, and that one can have a
		// path. One that is not its own may be that of something it talks to, before it
		// has a page itself.
		enough := 2
		if !own {
			enough = 5
		}
		if address == "" || times < enough {
			continue
		}
		framed, err := ask(ctx, address)
		if err != nil {
			asked[address] = time.Now()
			continue
		}
		p.change(prog, func(s *ProgramState) { s.Phase, s.Address, s.Framed = Running, address, framed })
		return
	}
}

// listening returns the first address of a program where something listens, without those
// to skip, and whether it has the port that the program was given.
func (p *Previews) listening(ctx context.Context, prog *program, skip func(address string) bool) (address string, own bool) {
	p.mu.Lock()
	given := "http://" + net.JoinHostPort("localhost", strconv.Itoa(prog.port)) + "/"
	var others []string
	for _, printed := range prog.printed.all() {
		switch port := portOf(printed); {
		case port == prog.port:
			given = printed
		case !p.isOfAnother(prog, port):
			others = append(others, printed)
		}
	}
	p.mu.Unlock()
	for _, address := range append([]string{given}, others...) {
		if !skip(address) && listens(ctx, address) {
			return address, address == given
		}
	}
	return "", false
}

func listens(ctx context.Context, address string) bool {
	dialer := net.Dialer{Timeout: time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort("localhost", strconv.Itoa(portOf(address))))
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// ask gets a page once, and returns whether it allows to be shown inside the console. It
// fails when what listens there has no page.
func ask(ctx context.Context, address string) (framed bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, firstPage)
	defer cancel()
	client := &http.Client{
		Transport: &http.Transport{
			DisableKeepAlives: true,
			// A development server makes its certificate itself, and it is on this computer.
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // see above
		},
		// The browser follows it. The first answer says enough, and another one may come
		// from anywhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "text/html")
	resp, err := client.Do(req)
	if errors.Is(err, context.DeadlineExceeded) {
		return true, nil // it takes its time, which the person sees as well
	}
	if err != nil {
		return false, err
	}
	_ = resp.Body.Close()
	return allowsFrame(resp), nil
}

// allowsFrame reads what a page says about pages that show it.
func allowsFrame(resp *http.Response) bool {
	if to, err := resp.Location(); err == nil && to.Hostname() != "localhost" {
		return false // to sign in elsewhere, which no such page allows inside another
	}
	said := false
	for _, policy := range resp.Header.Values("Content-Security-Policy") {
		for directive := range strings.FieldsFuncSeq(strings.ToLower(policy), func(r rune) bool { return r == ';' || r == ',' }) {
			words := strings.Fields(directive)
			if len(words) == 0 || words[0] != "frame-ancestors" {
				continue
			}
			if !slices.ContainsFunc(words[1:], isConsole) {
				return false
			}
			said = true
		}
	}
	// The older header counts only without the policy.
	older := strings.ToUpper(resp.Header.Get("X-Frame-Options"))
	return said || older != "DENY" && older != "SAMEORIGIN"
}

// isConsole reports whether the console is among the pages that a source of a policy means.
func isConsole(source string) bool {
	return source == "*" || source == "http:" || strings.HasPrefix(strings.TrimPrefix(source, "http://"), "localhost")
}

// addresses collects those of this computer that a program prints, each once.
type addresses struct {
	mu    sync.Mutex
	line  []byte // the last one, while it is not complete
	found []string
}

var ofThisComputer = regexp.MustCompile(`https?://(?:localhost|127\.0\.0\.1|0\.0\.0\.0|\[::1?\])(?::\d+)?(?:/[^\s"'<>()\[\]]*)?`)

// longestLine bounds a line that never ends.
const longestLine = 16 << 10

func (a *addresses) Write(b []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.line = append(a.line, b...)
	end := bytes.LastIndexByte(a.line, '\n')
	if end < 0 && len(a.line) < longestLine {
		return len(b), nil
	}
	if end < 0 {
		end = len(a.line) - 1
	}
	for _, text := range ofThisComputer.FindAllString(string(a.line[:end+1]), -1) {
		if address, ok := here(text); ok && !slices.Contains(a.found, address) {
			a.found = append(a.found, address)
		}
	}
	a.line = bytes.Clone(a.line[end+1:])
	return len(b), nil
}

func (a *addresses) all() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.found)
}

// here returns an address as the browser of this computer reaches it. Its cookies belong
// to the name, so all pages have the same one.
func here(text string) (string, bool) {
	u, err := url.Parse(strings.TrimRight(text, ".,;:!"))
	if err != nil {
		return "", false
	}
	u.Host = net.JoinHostPort("localhost", strconv.Itoa(portIn(u)))
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), true
}

// portIn returns the port of an address, which can be the usual one of its scheme.
func portIn(u *url.URL) int {
	if port, err := strconv.Atoi(u.Port()); err == nil {
		return port
	}
	if u.Scheme == "https" {
		return 443
	}
	return 80
}
