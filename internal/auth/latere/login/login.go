// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package login is the sign-in of this computer at Latere.
//
// There is one, for the person at the computer and for all of their programs. It is in the file
// of the latere command, in the form that this command reads and writes: whichever program signs
// in, renews the sign-in or ends it does so for the others.
//
// The service takes each refresh token once. When one comes a second time it takes that for a
// theft and ends the sign-in. So nothing else has a copy of it, a browser neither, and programs
// that renew it take turns by a lock beside the file. The latere command does not know that lock.
// It renews a minute before the end and this package three, so that they seldom meet.
package login

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/oauth2"
	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

const (
	// renewBefore is how long before its end an access token is renewed.
	renewBefore = 3 * time.Minute
	// turn is how long a program waits for its turn and then for the service.
	turn = 30 * time.Second
	// endingTakes is how long the service has to end a sign-in there.
	endingTakes = 10 * time.Second
)

var (
	// ErrNone is that nobody is signed in on this computer.
	ErrNone = errors.New("nobody is signed in at Latere on this computer")
	// ErrEnded is that the service takes the sign-in no more.
	ErrEnded = errors.New("the sign-in at Latere has ended")
	// ErrElsewhere is that the sign-in of this computer is at another service.
	ErrElsewhere = errors.New("this computer is signed in at another service")
	// ErrNotGiven is that the service gives no token for another service. The person has signed in
	// with a program that it knows nothing of the kind about.
	ErrNotGiven = errors.New("the sign-in service gives no token for this")
	// ErrNameless is that the sign-in does not say who has signed in.
	ErrNameless = errors.New("the sign-in of this computer names nobody")
)

// A Keeper has the sign-in of this computer. Any number of them, in any number of programs, can
// have the same one.
type Keeper struct {
	file   string
	config oidc.Config
	issuer string // how the tokens name the service, when that is not its address
	client *oidc.Client
	known  known
	// refused is the refresh token that the service has not taken. It would not take it the next
	// time either.
	refused atomic.Pointer[string]
}

const (
	// Service is the address of Latere's sign-in service.
	Service = "https://auth.latere.ai"
	// Client is the name of this program there. It has no secret, as every copy of it would have it.
	Client = "wallfacer"
	// BrowserReturnsTo is the one address on this computer to which the service sends a browser back
	// for this program.
	BrowserReturnsTo = "http://localhost:8080/callback"
)

// Settings returns the service and the program that the AUTH_ variables name. What none of them
// says is left empty, see [Open].
func Settings(lookup func(name string) string) oidc.Config {
	return oidc.Config{
		AuthURL: lookup("AUTH_URL"), ClientID: lookup("AUTH_CLIENT_ID"), ClientSecret: lookup("AUTH_CLIENT_SECRET"),
		RedirectURL: lookup("AUTH_REDIRECT_URL"), CookieKey: lookup("AUTH_COOKIE_KEY"),
	}
}

// Open returns what keeps the sign-in at the service that config names. What config leaves empty
// is that of this program at Latere. issuer is how the tokens name the service, when that is not
// its address. It takes over the sign-in of an earlier Wallfacer, and when only that fails there
// is a Keeper beside the error.
func Open(ctx context.Context, config oidc.Config, issuer string) (*Keeper, error) {
	k, err := keeperOf(os.Getenv, complete(config), issuer)
	if err != nil {
		return nil, err
	}
	wait, stop := context.WithTimeout(ctx, turn)
	defer stop()
	return k, k.takeOver(wait)
}

// Found returns what keeps the sign-in that a program with some variables finds. Nobody can sign
// in with it. It costs little, so it can be asked for each time that something depends on the
// sign-in.
func Found(lookup func(name string) string) (*Keeper, error) {
	config := complete(Settings(lookup))
	config.RedirectURL = "" // it is for a sign-in, and the library writes into the log about it
	return keeperOf(lookup, config, lookup("AUTH_ISSUER"))
}

func keeperOf(lookup func(name string) string, config oidc.Config, issuer string) (*Keeper, error) {
	file, err := Path(lookup)
	if err != nil {
		return nil, err
	}
	client := oidc.New(config)
	if client == nil {
		return nil, errors.New("make a client of the sign-in service; check the AUTH_ variables")
	}
	return &Keeper{file: file, config: config, issuer: issuer, client: client}, nil
}

// complete fills in what config leaves empty.
func complete(config oidc.Config) oidc.Config {
	config.AuthURL = cmp.Or(config.AuthURL, Service)
	config.ClientID = cmp.Or(config.ClientID, Client)
	config.RedirectURL = cmp.Or(config.RedirectURL, BrowserReturnsTo)
	if len(config.Scopes) == 0 {
		config.Scopes = []string{"openid", "email", "profile", "offline_access"}
	}
	if config.ClientSecret == "" && config.CookieKey == "" {
		// It only has to hold from the way to the service until the way back.
		config.CookieKey = rand.Text()
	}
	// A browser takes no cookie marked as secure from an address without encryption.
	config.InsecureCookies = config.InsecureCookies || strings.HasPrefix(config.RedirectURL, "http://")
	return config
}

// File is where the sign-in is.
func (k *Keeper) File() string { return k.file }

// Service is the address of the service.
func (k *Keeper) Service() string { return k.client.AuthURL() }

// usable returns the sign-in, or why there is none that the service would take.
func (k *Keeper) usable() (saved, error) {
	s, err := k.read()
	if err != nil {
		return saved{}, err
	}
	if s.RefreshToken == "" && !s.holds(0) {
		return saved{}, ErrEnded
	}
	if refused := k.refused.Load(); refused != nil && *refused == s.RefreshToken {
		return saved{}, ErrEnded
	}
	return s, nil
}

// Who returns the ID of the person who is signed in, or "". It asks nobody.
func (k *Keeper) Who() string {
	s, err := k.usable()
	if err != nil {
		return ""
	}
	return s.says().Sub
}

// Organization returns the ID of the organization that the sign-in is for, or "" when it is for the
// person alone. Another service that is shown the person sees them as a member of that one only.
func (k *Keeper) Organization() string {
	s, err := k.usable()
	if err != nil {
		return ""
	}
	return s.says().OrgID
}

// Token returns an access token for the service itself, and renews one that ends soon. When ctx
// ends meanwhile it is renewed all the same: what the service answers is from then on the only
// sign-in that there is.
func (k *Keeper) Token(ctx context.Context) (string, error) {
	s, err := k.usable()
	if err != nil {
		return "", err
	}
	if s.RefreshToken == "" || s.holds(renewBefore) {
		return s.AccessToken, nil
	}
	type answer struct {
		token string
		err   error
	}
	renewed := make(chan answer, 1)
	go func() {
		ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), turn)
		defer stop()
		token, err := k.renew(ctx)
		renewed <- answer{token, err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case a := <-renewed:
		return a.token, a.err
	}
}

// renew renews the sign-in unless another program has done it meanwhile.
func (k *Keeper) renew(ctx context.Context) (string, error) {
	lock, err := k.alone(ctx)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	s, err := k.usable()
	for err == nil && !s.holds(renewBefore) {
		next, asked := k.ask(ctx, s)
		if asked == nil {
			return next.AccessToken, k.write(next)
		}
		if !isRefusal(asked) {
			if s.holds(0) {
				return s.AccessToken, nil
			}
			return "", fmt.Errorf("renew the sign-in at Latere: %w", asked)
		}
		// Somebody may have signed in anew meanwhile, with the latere command, which does not wait
		// for its turn.
		k.refused.Store(new(s.RefreshToken))
		s, err = k.usable()
	}
	return s.AccessToken, err
}

// ask has the service give new tokens for the old ones.
func (k *Keeper) ask(ctx context.Context, s saved) (saved, error) {
	config := oidc.Config{AuthURL: k.config.AuthURL, ClientID: s.ClientID, Scopes: k.config.Scopes}
	if s.ClientID == k.config.ClientID {
		config.ClientSecret = k.config.ClientSecret
	}
	next, err := oidc.New(config).RefreshTokenContext(ctx, s.RefreshToken)
	if err != nil {
		return saved{}, err
	}
	return saved{
		AccessToken: next.AccessToken, RefreshToken: cmp.Or(next.RefreshToken, s.RefreshToken), ClientID: s.ClientID,
		TokenType: "Bearer", ExpiresAt: next.Expiry, IssuedAt: time.Now().UTC(),
	}, nil
}

// isRefusal reports whether the service has said no, and not that it cannot answer now.
func isRefusal(err error) bool {
	answer, ok := errors.AsType[*oauth2.RetrieveError](err)
	return ok && answer.Response != nil &&
		(answer.Response.StatusCode == http.StatusBadRequest || answer.Response.StatusCode == http.StatusUnauthorized)
}

// save makes a new sign-in that of this computer.
func (k *Keeper) save(ctx context.Context, token *oauth2.Token) error {
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), turn)
	defer stop()
	lock, err := k.alone(ctx)
	if err != nil {
		return err
	}
	defer lock.Close()
	if _, err := k.read(); errors.Is(err, ErrElsewhere) {
		return fmt.Errorf("%w; name another file in %s to have both", err, fileVar)
	}
	return k.write(saved{
		AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, ClientID: k.config.ClientID,
		TokenType: "Bearer", ExpiresAt: token.Expiry, IssuedAt: time.Now().UTC(),
	})
}

// End signs this computer out, with all of its programs. The service is told, so that nobody
// can go on with a copy. When it does not answer, this computer is signed out all the same.
func (k *Keeper) End(ctx context.Context) error {
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), turn)
	defer stop()
	lock, err := k.alone(ctx)
	if err != nil {
		return err
	}
	defer lock.Close()
	switch s, err := k.read(); {
	case errors.Is(err, ErrNone):
		return nil
	case errors.Is(err, ErrElsewhere):
		return err
	case err == nil && s.RefreshToken != "":
		if err := k.revoke(ctx, s); err != nil {
			logger.Main.WarnContext(ctx, "the sign-in is deleted on this computer, and the service has not confirmed its end", "error", err)
		}
	}
	if err := wholefile.Remove(k.file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete the sign-in of this computer: %w", err)
	}
	return nil
}

func (k *Keeper) revoke(ctx context.Context, s saved) error {
	ctx, stop := context.WithTimeout(ctx, endingTakes)
	defer stop()
	form := url.Values{"token": {s.RefreshToken}, "token_type_hint": {"refresh_token"}, "client_id": {s.ClientID}}
	if s.ClientID == k.config.ClientID && k.config.ClientSecret != "" {
		form.Set("client_secret", k.config.ClientSecret)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(k.config.AuthURL, "/")+"/revoke", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	answer, err := otel.HTTPClient().Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }() // nothing in it is read
	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answers %s", request.URL, answer.Status)
	}
	return nil
}

// tokenRefused finds the answer that no token is given. The library has no type for it, and
// writes the status of the service into its error.
var tokenRefused = regexp.MustCompile(`^oidc: actor token for .*?: 4\d\d: `)

// Actor returns a token with which the person who is signed in can be shown to another service.
// The service has to have allowed that to the program with which the person signed in, else it
// fails with [ErrNotGiven].
func (k *Keeper) Actor(ctx context.Context, audience string) (string, error) {
	token, err := k.Token(ctx)
	if err != nil {
		return "", err
	}
	actor, _, err := k.client.ActorToken(ctx, &oidc.Session{AccessToken: token}, audience)
	if err == nil {
		return actor, nil
	}
	if tokenRefused.MatchString(err.Error()) {
		return "", fmt.Errorf("%w: %w", ErrNotGiven, err)
	}
	return "", fmt.Errorf("ask Latere for a token: %w", err)
}
