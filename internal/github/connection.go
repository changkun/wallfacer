// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// The reasons why there is no connection.
var (
	// ErrNoApp means that no GitHub App is set.
	ErrNoApp = errors.New("github: no app is set")
	// ErrAppRefused means that GitHub does not know the app, or that its owner
	// has not switched on the sign-in with a code.
	ErrAppRefused = errors.New("github: the app cannot connect with a code")
	// ErrNotConnected means that the person has not connected an account.
	ErrNotConnected = errors.New("github: not connected")
	// ErrNotRead means that what was kept of the connection cannot be read.
	ErrNotRead = errors.New("github: the connection cannot be read")
)

// Keeper is where the connection survives a restart.
type Keeper interface {
	Load() (string, error) // "" when there is none
	Save(value string) error
	Delete() error
}

// A Connection is the connection of one person to GitHub. The person allows it
// with a code: they enter it on a page of GitHub, on any device, and no address
// of this computer has to be known to GitHub.
//
// Tokens end after some hours. A connection renews them when they are needed,
// once at a time, because each renewal ends the pair of tokens before it.
type Connection struct {
	app  func() App
	keep Keeper

	// renewing is held while GitHub is asked for tokens. It is apart from mu, so
	// that the state can be shown meanwhile.
	renewing sync.Mutex

	mu    sync.Mutex
	grant *grant // nil when there is none; valid once read is set
	read  bool
	// unkept is set when grant is newer than what is kept.
	unkept bool
	code   *code // waits for the person, or nil
}

// NewConnection returns the connection that keep holds. app is asked each time,
// because a person can change it in the settings.
func NewConnection(app func() App, keep Keeper) *Connection {
	return &Connection{app: app, keep: keep}
}

// grant is what GitHub gave for one person. It is kept as JSON.
type grant struct {
	// The app and the address that it is for. It is of no use with others.
	URL      string `json:"url"`
	ClientID string `json:"client_id"`

	Login   string    `json:"login"`
	Access  string    `json:"access_token"`
	Refresh string    `json:"refresh_token,omitempty"`
	Expiry  time.Time `json:"expiry,omitzero"`
	// Ended is set when GitHub does not renew it any more. The name stays, to say
	// whose connection it was.
	Ended bool `json:"ended,omitzero"`
}

// expiryMargin renews a token before a request with it can meet its end.
const expiryMargin = time.Minute

func (g *grant) usable() bool {
	return !g.Ended && (g.Expiry.IsZero() || time.Now().Add(expiryMargin).Before(g.Expiry))
}

func (g *grant) isFor(app App) bool { return g.URL == app.url() && g.ClientID == app.ClientID }

type code struct {
	app      App
	device   string
	user     string
	page     string
	until    time.Time
	interval time.Duration
	next     time.Time // GitHub may not be asked before this time
}

// Status is what the settings show about the connection.
//
//ts:export GitHubConnection
type Status struct {
	// Available is false when no app is set, so that nobody can connect.
	Available bool `json:"available"`
	// Login is the name of the connected account, or empty.
	Login string `json:"login"`
	// Ended is true when GitHub no longer accepts the connection of Login.
	Ended bool `json:"ended"`
	// Code is what the person has to enter on GitHub now, or null.
	Code *Code `json:"code"`
	// RepositoriesURL is the page to choose the repositories on, and ForgetURL
	// the one on which GitHub forgets the app.
	RepositoriesURL string `json:"repositories_url"`
	ForgetURL       string `json:"forget_url"`
	// App is the person's own app, and empty while the public one is used.
	App App `json:"app"`
}

// Code is what a person enters on a page of GitHub to connect their account.
//
//ts:export GitHubCode
type Code struct {
	Code      string    `json:"code"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Connect asks GitHub for a code. Status says when the person has entered it. A
// code from before is no longer waited for.
func (c *Connection) Connect(ctx context.Context) (Status, error) {
	app := c.app()
	if app.ClientID == "" {
		return Status{}, ErrNoApp
	}
	var answer struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
		Error           string `json:"error"`
	}
	err := signIn(ctx, app, "/login/device/code", url.Values{"client_id": {app.ClientID}}, &answer)
	if errors.Is(err, ErrNotFound) || answer.Error != "" {
		return Status{}, fmt.Errorf("%w: %s", ErrAppRefused, cmp.Or(answer.Error, "not found"))
	}
	if err != nil {
		return Status{}, err
	}
	interval := time.Duration(max(answer.Interval, 1)) * time.Second
	c.mu.Lock()
	c.code = &code{
		app: app, device: answer.DeviceCode, user: answer.UserCode, page: answer.VerificationURI,
		until: time.Now().Add(time.Duration(answer.ExpiresIn) * time.Second), interval: interval, next: time.Now().Add(interval),
	}
	c.mu.Unlock()
	return c.show(), nil
}

// Status returns the state of the connection. While a code waits for the person,
// it asks GitHub whether they entered it, as often as GitHub allows and no more.
func (c *Connection) Status(ctx context.Context) (Status, error) {
	if waiting := c.due(); waiting != nil {
		if err := c.redeem(ctx, waiting); err != nil {
			return Status{}, err
		}
	}
	if err := c.load(); err != nil {
		return Status{}, err
	}
	return c.show(), nil
}

// IsConnected reports whether the person has connected an account, also when GitHub no longer
// accepts that. It asks nobody.
func (c *Connection) IsConnected() (bool, error) {
	if err := c.load(); err != nil {
		return false, err
	}
	return c.show().Login != "", nil
}

// due returns the code that GitHub may be asked about now, and puts off the next
// question.
func (c *Connection) due() *code {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.code == nil {
		return nil
	}
	now := time.Now()
	if now.After(c.code.until) || c.code.app != c.app() {
		c.code = nil
		return nil
	}
	if now.Before(c.code.next) {
		return nil
	}
	c.code.next = now.Add(c.code.interval)
	return c.code
}

// redeem asks for the tokens of a code. It is no error that the person has not
// entered it yet, or that they refused.
func (c *Connection) redeem(ctx context.Context, waiting *code) error {
	c.renewing.Lock()
	defer c.renewing.Unlock()
	g, refused, err := askTokens(ctx, waiting.app, url.Values{
		"device_code": {waiting.device},
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
	})
	if err != nil {
		return err
	}
	switch refused.Error {
	case "":
	case "authorization_pending":
		return nil
	case "slow_down":
		c.mu.Lock()
		waiting.interval = max(waiting.interval+5*time.Second, time.Duration(refused.Interval)*time.Second)
		waiting.next = time.Now().Add(waiting.interval)
		c.mu.Unlock()
		return nil
	default: // the code ended, or the person said no
		c.forget(waiting)
		return nil
	}
	var who struct {
		Login string `json:"login"`
	}
	if err := request(ctx, http.MethodGet, waiting.app.api("/user"), g.Access, nil, &who); err != nil {
		return fmt.Errorf("ask who allowed the connection: %w", err)
	}
	g.Login = who.Login
	if err := c.set(g); err != nil {
		return err
	}
	c.forget(waiting)
	return nil
}

func (c *Connection) forget(done *code) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.code == done {
		c.code = nil
	}
}

// Disconnect deletes the connection on this computer. GitHub forgets the app
// only on its own page, which Status names.
func (c *Connection) Disconnect() error {
	c.renewing.Lock()
	defer c.renewing.Unlock()
	if err := c.keep.Delete(); err != nil {
		return fmt.Errorf("delete the connection to GitHub: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.grant, c.read, c.unkept, c.code = nil, true, false, nil
	return nil
}

func (c *Connection) show() Status {
	app := c.app()
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Status{Available: app.ClientID != "", RepositoriesURL: app.installPage(), ForgetURL: app.forgetPage()}
	if app != Public {
		s.App = app
	}
	if c.grant != nil && c.grant.isFor(app) {
		s.Login, s.Ended = c.grant.Login, c.grant.Ended
	}
	if c.code != nil {
		s.Code = &Code{Code: c.code.user, URL: c.code.page, ExpiresAt: c.code.until}
	}
	return s
}

// token returns a token for app, renewed when it has ended. A token that GitHub
// did not accept is given as refused, and is renewed whatever its time says.
func (c *Connection) token(ctx context.Context, app App, refused string) (string, error) {
	if err := c.load(); err != nil {
		return "", err
	}
	if g := c.current(app); g != nil && g.usable() && g.Access != refused {
		return g.Access, nil
	}
	c.renewing.Lock()
	defer c.renewing.Unlock()

	// Somebody else may have renewed it meanwhile: another request, or another
	// wallfacer on this computer that shares what is kept.
	if err := c.reload(); err != nil {
		return "", err
	}
	g := c.current(app)
	switch {
	case g == nil:
		return "", ErrNotConnected
	case g.Ended:
		return "", ErrUnauthorized
	case g.usable() && g.Access != refused:
		return g.Access, nil
	}
	renewed, err := renew(ctx, app, *g)
	if err != nil {
		return "", err
	}
	if renewed.Ended {
		// The other wallfacer can have been quicker by a moment. Then its pair is
		// kept, and ours ended for that reason.
		if err := c.reload(); err != nil {
			return "", err
		}
		if now := c.current(app); now != nil && now.usable() && now.Access != g.Access {
			return now.Access, nil
		}
	}
	if err := c.set(renewed); err != nil {
		// The pair before it is of no use any more, so this one is used for as
		// long as the program runs.
		logger.Main.Error("the renewed connection to GitHub could not be kept; connect again after a restart", "error", err)
	}
	if renewed.Ended {
		return "", ErrUnauthorized
	}
	return renewed.Access, nil
}

// renew returns g with new tokens, or as ended when GitHub does not renew it.
func renew(ctx context.Context, app App, g grant) (grant, error) {
	if g.Refresh != "" {
		fresh, refused, err := askTokens(ctx, app, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {g.Refresh}})
		if err != nil {
			return grant{}, fmt.Errorf("renew the connection to GitHub: %w", err)
		}
		if refused.Error == "" {
			fresh.Login = g.Login
			return fresh, nil
		}
		logger.Main.Warn("GitHub does not renew the connection", "reason", refused.Error)
	}
	return grant{URL: g.URL, ClientID: g.ClientID, Login: g.Login, Ended: true}, nil
}

func (c *Connection) current(app App) *grant {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.grant == nil || !c.grant.isFor(app) {
		return nil
	}
	return new(*c.grant)
}

// set keeps g, and uses it from now on also when it could not be kept.
func (c *Connection) set(g grant) error {
	data, err := json.Marshal(g, jsonopt.Write)
	if err == nil {
		err = c.keep.Save(string(data))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.grant, c.read, c.unkept = &g, true, err != nil
	if err != nil {
		return fmt.Errorf("keep the connection to GitHub: %w", err)
	}
	return nil
}

// load reads what was kept, once.
func (c *Connection) load() error {
	c.mu.Lock()
	read := c.read
	c.mu.Unlock()
	if read {
		return nil
	}
	return c.reload()
}

// reload reads what is kept now, unless it is older than what is in use.
func (c *Connection) reload() error {
	c.mu.Lock()
	unkept := c.unkept
	c.mu.Unlock()
	if unkept {
		return nil
	}
	data, err := c.keep.Load()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotRead, err)
	}
	var g *grant
	if data != "" {
		g = &grant{}
		if err := json.Unmarshal([]byte(data), g, jsonopt.Read); err != nil {
			return fmt.Errorf("%w: %w", ErrNotRead, err)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.grant, c.read = g, true
	return nil
}

// tokenRefusal is why GitHub gave no tokens. It comes with the status of a
// success.
type tokenRefusal struct {
	Error    string `json:"error"`
	Interval int    `json:"interval"`
}

func askTokens(ctx context.Context, app App, form url.Values) (grant, tokenRefusal, error) {
	form.Set("client_id", app.ClientID)
	var answer struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		tokenRefusal
	}
	if err := signIn(ctx, app, "/login/oauth/access_token", form, &answer); err != nil {
		return grant{}, tokenRefusal{}, err
	}
	if answer.Error == "" && answer.AccessToken == "" {
		return grant{}, tokenRefusal{}, errors.New("github: the answer has no token")
	}
	g := grant{URL: app.url(), ClientID: app.ClientID, Access: answer.AccessToken, Refresh: answer.RefreshToken}
	if answer.ExpiresIn > 0 {
		g.Expiry = time.Now().Add(time.Duration(answer.ExpiresIn) * time.Second).UTC()
	}
	return g, answer.tokenRefusal, nil
}

// signIn posts a form to a page of the sign-in, which is no part of the API.
func signIn(ctx context.Context, app App, path string, form url.Values, answer any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, app.url()+path, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("github: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	return send(req, answer)
}
