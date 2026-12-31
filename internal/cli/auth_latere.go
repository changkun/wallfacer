// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sync/atomic"
	"time"

	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/logger"
)

// latereSettings is the sign-in service as the settings of a place describe it, which is the one
// that `wallfacer run` uses there.
func latereSettings(p backup.Place) (_ oidc.Config, issuer string, _ error) {
	saved, err := envconfig.ReadRaw(p.EnvFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return oidc.Config{}, "", fmt.Errorf("read the settings: %w", err)
	}
	of := func(name string) string { return envconfig.Lookup(saved, name) }
	return login.Settings(of), of("AUTH_ISSUER"), nil
}

// latereAccount returns the sign-in of this computer at latere.ai.
func latereAccount(ctx context.Context, p backup.Place) (*login.Keeper, error) {
	config, issuer, err := latereSettings(p)
	if err != nil {
		return nil, err
	}
	return openLatere(ctx, config, issuer)
}

func openLatere(ctx context.Context, config oidc.Config, issuer string) (*login.Keeper, error) {
	keeper, err := login.Open(ctx, config, issuer)
	if keeper == nil {
		return nil, err
	}
	if err != nil {
		logger.Main.Warn("the sign-in that an earlier Wallfacer had is not taken over", "error", err)
	}
	return keeper, nil
}

// A latereLogin signs this computer in at latere.ai, and says on out what the person has to do.
type latereLogin struct {
	keeper *login.Keeper
	// returnsTo is the address to which the service sends a browser back.
	returnsTo string
	out       io.Writer
	open      func(ctx context.Context, address string) error // see joiner
}

// run signs in for an organization, or for the person alone when it is empty. A sign-in that is
// there already stays, unless the person has asked for another organization.
func (l latereLogin) run(ctx context.Context, organization string, asked bool) error {
	person, err := l.keeper.Person(ctx)
	if errors.Is(err, login.ErrElsewhere) {
		return fmt.Errorf("%w; 'wallfacer auth logout' ends that sign-in when AUTH_URL names the service", err)
	}
	if person != nil && (!asked || organization == l.keeper.Organization()) {
		_, _ = fmt.Fprintf(l.out, "Already signed in at latere.ai as %s.\n", whoIs(person))
		return nil
	}
	code, err := l.keeper.Code(ctx, organization)
	switch {
	case errors.Is(err, login.ErrNoCodes):
		err = l.inBrowser(ctx, organization)
	case err == nil:
		err = l.withCode(ctx, code)
	}
	if err != nil {
		return err
	}
	if person, _ = l.keeper.Person(ctx); person == nil { // its error is that a name is not known
		person = &login.Person{Sub: l.keeper.Who()}
	}
	_, _ = fmt.Fprintf(l.out, "Signed in at latere.ai as %s. The latere command is signed in as well.\n", whoIs(person))
	return nil
}

func (l latereLogin) withCode(ctx context.Context, code *login.Code) error {
	_, _ = fmt.Fprintf(l.out, "To sign in, open this page and check that it shows the code %s:\n\n  %s\n\n", code.Text, code.Filled)
	showPage(ctx, l.out, l.open, code.Filled)
	_, _ = fmt.Fprintf(l.out, "Waiting until you confirm it there. The code works for %d minutes.\n", int(time.Until(code.Expires).Round(time.Minute).Minutes()))
	return l.keeper.Confirmed(ctx, code)
}

// inBrowser has the service send the browser back to this program, which waits for it at the one
// address that the service knows.
func (l latereLogin) inBrowser(ctx context.Context, organization string) error {
	at, err := url.Parse(l.returnsTo)
	if err != nil {
		return fmt.Errorf("read AUTH_REDIRECT_URL: %w", err)
	}
	listener, err := listenAlone(ctx, net.JoinHostPort(at.Hostname(), cmp.Or(at.Port(), "80")))
	if err != nil {
		instead := "If Wallfacer is running there, sign in on its page. Otherwise run 'latere login'"
		if organization != "" { // the page signs in for the person alone
			instead = "Stop the program that is running there, and run this command again"
		}
		return fmt.Errorf("the page of the sign-in returns to %s://%s, which this command cannot use (%w). %s", at.Scheme, at.Host, err, instead)
	}
	back := make(chan error, 1)
	server := &http.Server{Handler: l.pages(at.Path, organization, back), ReadHeaderTimeout: 10 * time.Second}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = server.Serve(listener) // it ends when the sign-in does
	}()
	defer func() {
		// The browser gets the last page whole, but does not hold the command up.
		last, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer stop()
		if server.Shutdown(last) != nil {
			_ = server.Close() // only the browser would notice
		}
		<-stopped
	}()
	begin := (&url.URL{Scheme: at.Scheme, Host: at.Host, Path: "/login"}).String()
	_, _ = fmt.Fprintf(l.out, "To sign in, open this page in a browser on this computer:\n\n  %s\n\n", begin)
	showPage(ctx, l.out, l.open, begin)
	select {
	case err := <-back:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// pages are what a browser needs here to sign in. What came of it goes to back.
func (l latereLogin) pages(callback, organization string, back chan<- error) http.Handler {
	var returned atomic.Bool
	pages := http.NewServeMux()
	pages.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) { l.keeper.Begin(w, r, organization) })
	pages.HandleFunc("GET "+callback, func(w http.ResponseWriter, r *http.Request) {
		returned.Store(true)
		l.keeper.Finish(w, r)
	})
	pages.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if !returned.Load() {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		text, result := "You are signed in. You can close this page.", error(nil)
		if why := r.URL.Query().Get("auth_error"); why != "" {
			text, result = "The sign-in failed. The terminal says why.", fmt.Errorf("the sign-in failed: %s", why)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, text) // the sign-in is as good when the browser is gone
		select {
		case back <- result:
		default: // the page was loaded again
		}
	})
	return pages
}

// listenAlone listens at an address at which nobody answers yet. A system can let two programs have
// the same port, one of them on all networks, and the browser may then meet the other one.
func listenAlone(ctx context.Context, address string) (net.Listener, error) {
	dialer := net.Dialer{Timeout: time.Second}
	if other, err := dialer.DialContext(ctx, "tcp", address); err == nil {
		_ = other.Close() // nothing was sent
		return nil, errors.New("another program uses the port")
	}
	return new(net.ListenConfig).Listen(ctx, "tcp", address)
}

// showLatere says who is signed in at latere.ai. alone is set when nothing else was said.
func showLatere(ctx context.Context, out io.Writer, keeper *login.Keeper, alone bool) error {
	person, err := keeper.Person(ctx)
	switch {
	case errors.Is(err, login.ErrNone):
		if alone {
			_, _ = fmt.Fprintf(out, "Not signed in. There is no sign-in in %s.\n", keeper.File())
		}
		return nil
	case errors.Is(err, login.ErrEnded):
		_, _ = fmt.Fprintln(out, "The sign-in at latere.ai has ended; run 'wallfacer auth login'.")
		return nil
	case person == nil:
		return err
	}
	_, _ = fmt.Fprintf(out, "Signed in at latere.ai as %s.\n  principal_id: %s\n  org_id:       %s\n", whoIs(person), person.Sub, cmp.Or(keeper.Organization(), "none (personal)"))
	if len(person.Organizations) > 0 {
		_, _ = fmt.Fprintln(out, "  organizations, for 'wallfacer auth login --org':")
		for _, o := range person.Organizations {
			_, _ = fmt.Fprintf(out, "    %s  %s\n", o.ID, o.Name)
		}
	}
	if err != nil {
		_, _ = fmt.Fprintf(out, "Whether that is still so is not known: %v.\n", err)
	}
	return nil
}

func whoIs(p *login.Person) string {
	switch {
	case p.Name != "" && p.Email != "":
		return fmt.Sprintf("%s <%s>", p.Name, p.Email)
	default:
		return cmp.Or(p.Name, p.Email, p.Sub)
	}
}
