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
	"slices"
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

var (
	failOrgsUnavailable = newFailure(http.StatusBadGateway, "organizations_unavailable",
		"The sign-in service did not answer. Wait a moment, then switch again.")
	failNotInOrg = newFailure(http.StatusForbidden, "organization_not_member",
		"You are not a member of this organization. Ask one of its administrators for an invitation.")
)

// orgEntry is an organization of the signed-in user.
//
//ts:export Organization
type orgEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug,omitempty"`
}

// orgsResponse lists the organizations and names the one in use.
//
//ts:export OrganizationList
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

type switchOrgRequest struct {
	OrgID string `json:"org_id"` // empty for the personal account
}

//ts:export OrganizationSwitch
type switchOrgResponse struct {
	Redirect string `json:"redirect"`
}

//ts:export OrganizationSwitchPatch
type patchAuthMeResponse struct {
	RedirectURL string `json:"redirect_url"`
}

// switchOrg ends the session and returns the address that signs the user in to
// the organization they chose. It answers the request when it returns false; the
// browser then keeps the session it has.
//
// The auth service issues a token for the org_id of /login. An empty org_id is
// the personal account, while an address without one would keep the last
// organization.
func (h *Handler) switchOrg(w http.ResponseWriter, r *http.Request) (redirect string, ok bool) {
	sessions, ok := h.auth.(sessionReader)
	if !ok {
		fail(w, r, failSignInNotConfigured, nil)
		return "", false
	}
	if h.redirectSignInUnavailable(w, r) {
		return "", false
	}
	req, ok := decodeBody[switchOrgRequest](w, r)
	if !ok {
		return "", false
	}
	target := strings.TrimSpace(req.OrgID)
	if refresher, ok := h.auth.(tokenRefresher); ok {
		_ = refresher.UserFromRequest(w, r) // the session tells below whether there is a user
	}
	if target != "" {
		if refused := h.membershipRefusal(r, sessions, target); refused != nil {
			refused.answer(w, r)
			return "", false
		}
	}
	h.clearSession(w)
	return "/login?org_id=" + target, true
}

// membershipRefusal returns why the user cannot switch to the organization, or
// nil when they are a member. The auth service would ignore another one without
// a word.
func (h *Handler) membershipRefusal(r *http.Request, sessions sessionReader, target string) *refusal {
	session, err := sessions.GetSession(r)
	if err != nil || session == nil || session.AccessToken == "" {
		return &refusal{failure: failSignInRequired, cause: err}
	}
	orgs, err := fetchOrgs(r.Context(), h.authURL, session.AccessToken)
	if err != nil {
		return &refusal{failure: failOrgsUnavailable, cause: err}
	}
	if !slices.ContainsFunc(orgs, func(o orgEntry) bool { return o.ID == target }) {
		return &refusal{failure: failNotInOrg}
	}
	return nil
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

// SwitchOrg switches the organization (POST /api/me/switch-org) and answers with
// the address the browser has to open.
func (h *Handler) SwitchOrg(w http.ResponseWriter, r *http.Request) {
	if redirect, ok := h.switchOrg(w, r); ok {
		httpjson.Write(w, http.StatusOK, switchOrgResponse{Redirect: redirect})
	}
}

// PatchAuthMe does the same under an older address (PATCH /api/auth/me), with
// another name for the field.
func (h *Handler) PatchAuthMe(w http.ResponseWriter, r *http.Request) {
	if redirect, ok := h.switchOrg(w, r); ok {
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
