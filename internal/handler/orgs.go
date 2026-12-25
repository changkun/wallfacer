// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Org listing + switching endpoints. Both are cloud-only; local mode
// mounts no handler (same pattern as the other Phase 1 auth routes).
//
// Listing (GET /api/auth/orgs) proxies to the auth service's /me/orgs
// using the session's access token, so the user only sees orgs they
// are a member of.
//
// Switching (PATCH /api/auth/me) clears the wallfacer session
// cookie and returns a 303 redirect to /login?org_id=<target>. The
// browser follows; oidc.HandleLogin forwards org_id to /authorize;
// the auth service persists the choice on the SSO session and issues
// a new token scoped to the chosen org; wallfacer's /callback lands
// a fresh session cookie.

package handler

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/otel"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/logger"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// authHTTPClient calls the auth service with the otel transport so the
// hop joins the caller's trace. The auth service is a same-cluster
// call so even 10s is liberal.
var authHTTPClient = &http.Client{Timeout: 10 * time.Second, Transport: otel.Transport(nil)}

// httpGet is a package-level indirection so tests can substitute a
// fixed response without a full HTTP server stand-up.
var httpGet = func(req *http.Request) (*http.Response, error) {
	return authHTTPClient.Do(req)
}

// orgEntry is the subset of the auth service's /me/orgs payload the
// UI actually renders. Other fields (owner_id, joined_at) flow through
// unused today.
type orgEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug,omitempty"`
}

// orgsResponse is what GET /api/auth/orgs returns to the frontend.
// CurrentID is the caller's current org claim, so the renderer can
// mark it as active without a second round trip.
type orgsResponse struct {
	Orgs      []orgEntry `json:"orgs"`
	CurrentID string     `json:"current_id"`
}

// AuthOrgs returns the signed-in user's org list, or 204 when single-
// org or unauthenticated.
func (h *Handler) AuthOrgs(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// Pull the session to get the access token we forward to the auth
	// service. Without a session we have no Bearer to present to
	// /me/orgs, so 204 (matches the unauthenticated branch of
	// /api/auth/me).
	client, ok := h.auth.(sessionReader)
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// Force a refresh first when the provider supports it. Otherwise
	// an expired access token would produce a 401 from /me/orgs,
	// which fetchOrgs would surface as a 502 — confusing "network
	// error" signal for what is actually "your session needs to
	// refresh". UserFromRequest internally calls RefreshToken with
	// the stored refresh_token and updates the session cookie. The
	// subsequent GetSession read picks up the freshly-minted token.
	if refresher, ok := h.auth.(tokenRefresher); ok {
		_ = refresher.UserFromRequest(w, r)
	}
	sess, err := client.GetSession(r)
	if err != nil || sess == nil || sess.AccessToken == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	orgs, err := fetchOrgs(r.Context(), h.authURL, sess.AccessToken)
	if err != nil {
		// Treat upstream auth errors as "no orgs to show" rather
		// than surfacing a 502 to the frontend. The status-bar
		// renderer bails cleanly on 204, matching the behavior when
		// the user isn't in any org. The specific error lands in
		// the server log so operators can diagnose.
		logger.Handler.Warn("AuthOrgs: /me/orgs fetch failed", "error", err)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// No org memberships at all → 204. This is the one case where
	// there is genuinely nothing to render: the user isn't in any
	// org, the cloud tenant boundary doesn't apply to them, and the
	// status-bar renderer should bail. For 1+ orgs we return 200 so
	// the frontend can always surface the active org — even single-
	// org users get a visible label, which doubles as operator-
	// visible confirmation that /api/auth/orgs is wired correctly.
	if len(orgs) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	currentID, _ := claimsOrgFromContext(r.Context())
	httpjson.Write(w, http.StatusOK, orgsResponse{Orgs: orgs, CurrentID: currentID})
}

// sessionReader is the subset of AuthProvider the org-listing handler
// needs. *oidc.Client satisfies it via its GetSession method; tests
// substitute a fake. Kept narrow so the interface doesn't accidentally
// grow.
type sessionReader interface {
	GetSession(*http.Request) (*oidc.Session, error)
}

// tokenRefresher is the optional subset of AuthProvider that can
// auto-refresh an expired access token. *oidc.Client satisfies it via
// oidc.Client.UserFromRequest, which internally refreshes with the
// stored refresh token and updates the session cookie. When the
// provider doesn't implement this (test fakes, older cores), we skip
// the refresh step and the caller falls back to the stored access
// token as-is.
type tokenRefresher interface {
	UserFromRequest(http.ResponseWriter, *http.Request) *oidc.User
}

// patchAuthMeRequest is the PATCH /api/auth/me body. Only org_id is
// supported today; the target is looked up and verified server-side.
type patchAuthMeRequest struct {
	OrgID string `json:"org_id"`
}

// patchAuthMeResponse is returned with 200 when the switch request is
// accepted. The frontend follows RedirectURL; we don't 302 directly
// because the frontend PATCHes via fetch, which would make the browser
// follow silently instead of navigating.
type patchAuthMeResponse struct {
	RedirectURL string `json:"redirect_url"`
}

// doOrgSwitch validates the requested org switch, clears the local session
// cookie, and returns the /login URL the browser should follow. On any failure
// it has already written the error response and returns ok=false. Shared by the
// canonical SwitchOrg (POST /api/me/switch-org) and the legacy PatchAuthMe.
//
// The actual token refresh happens as part of the redirect: the auth service
// honors org_id on /authorize and mints a new token. /login?org_id=<uuid>
// scopes to that org; /login?org_id= (explicit empty) resets the SSO session's
// active_org to NULL (personal view). The explicit `?` matters: an absent
// ?org_id is a no-op on the auth side and would keep the prior org.
func (h *Handler) doOrgSwitch(w http.ResponseWriter, r *http.Request) (string, bool) {
	if h.auth == nil {
		httpjson.Write(w, http.StatusServiceUnavailable, map[string]string{"error": "auth not configured"})
		return "", false
	}
	// The switch completes through /login. Where that sign-in cannot return to
	// this instance, refuse before the session is cleared, so the browser keeps
	// the session it has.
	if h.redirectSignInUnavailable(w, r) {
		return "", false
	}
	req, ok := httpjson.DecodeBody[patchAuthMeRequest](w, r)
	if !ok {
		return "", false
	}
	req.OrgID = strings.TrimSpace(req.OrgID)
	client, ok := h.auth.(sessionReader)
	if !ok {
		httpjson.Write(w, http.StatusServiceUnavailable, map[string]string{"error": "auth not configured"})
		return "", false
	}
	if refresher, ok := h.auth.(tokenRefresher); ok {
		_ = refresher.UserFromRequest(w, r)
	}
	if req.OrgID != "" {
		// Membership check: give a clean 403 rather than letting the auth
		// service silently ignore the param.
		sess, err := client.GetSession(r)
		if err != nil || sess == nil || sess.AccessToken == "" {
			httpjson.Write(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
			return "", false
		}
		orgs, err := fetchOrgs(r.Context(), h.authURL, sess.AccessToken)
		if err != nil {
			httpjson.Write(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return "", false
		}
		isMember := false
		for _, o := range orgs {
			if o.ID == req.OrgID {
				isMember = true
				break
			}
		}
		if !isMember {
			httpjson.Write(w, http.StatusForbidden, map[string]string{"error": "not a member of target org"})
			return "", false
		}
	}
	h.clearSession(w)
	return "/login?org_id=" + req.OrgID, true
}

// sessionClearer is the optional subset of AuthProvider that expires the
// session cookie under the name and Secure setting the provider set it with.
// *oidc.Client satisfies it via its ClearSession method; test doubles that
// set no cookie of their own do not.
type sessionClearer interface {
	ClearSession(http.ResponseWriter)
}

// clearSession expires the caller's session cookie through the provider that
// set it. Over plain HTTP (a local instance) the client stores the session
// without the "__Host-" name prefix and the Secure attribute, which browsers
// refuse there, and the package-level oidc.ClearSession names only the
// prefixed cookie, so it would leave that session in the browser. A provider
// without the method falls back to the package-level default name.
func (h *Handler) clearSession(w http.ResponseWriter) {
	if c, ok := h.auth.(sessionClearer); ok {
		c.ClearSession(w)
		return
	}
	oidc.ClearSession(w)
}

// SwitchOrg is the canonical active-org switch (POST /api/me/switch-org) the
// latere-ui session store calls. Returns {redirect} for the SPA to follow.
func (h *Handler) SwitchOrg(w http.ResponseWriter, r *http.Request) {
	if redirect, ok := h.doOrgSwitch(w, r); ok {
		httpjson.Write(w, http.StatusOK, map[string]string{"redirect": redirect})
	}
}

// PatchAuthMe is the legacy org-switch endpoint (PATCH /api/auth/me), kept for
// the generated client; identical logic, {redirect_url} body.
func (h *Handler) PatchAuthMe(w http.ResponseWriter, r *http.Request) {
	if redirect, ok := h.doOrgSwitch(w, r); ok {
		httpjson.Write(w, http.StatusOK, patchAuthMeResponse{RedirectURL: redirect})
	}
}

// fetchOrgs calls auth.latere.ai/me/orgs with the given access token
// and returns the parsed org list. Non-2xx responses become errors so
// the caller can surface 502 to the frontend.
func fetchOrgs(ctx context.Context, authURL, accessToken string) ([]orgEntry, error) {
	if authURL == "" {
		return nil, errors.New("auth url not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(authURL, "/")+"/me/orgs", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := httpGet(req)
	if err != nil {
		return nil, fmt.Errorf("call /me/orgs: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("/me/orgs returned %d: %s", resp.StatusCode, string(body))
	}
	var out []orgEntry
	if err := json.UnmarshalRead(resp.Body, &out, jsonopt.Read); err != nil {
		return nil, fmt.Errorf("decode /me/orgs: %w", err)
	}
	return out, nil
}

// claimsOrgFromContext reads the current org claim from a validated
// principal in ctx. Returns "" when no principal or no org context.
func claimsOrgFromContext(ctx context.Context) (string, bool) {
	c, ok := auth.PrincipalFromContext(ctx)
	if !ok || c == nil {
		return "", false
	}
	return c.OrgID, true
}
