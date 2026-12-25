// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// The organizations of the signed-in person: GET /api/auth/orgs lists them, and
// POST /api/me/switch-org changes the one they act for.
//
// A session is for one organization, so a change ends it and leads through the
// sign-in again: the console opens the address it is answered with,
// /login?org_id=<organization>, and comes back with a session for the other one.
// The person is still signed in at the sign-in service and is not asked for
// anything there.

package handler

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/auth"
)

// orgsTimeout is how long a request about the organizations waits for the
// sign-in service.
const orgsTimeout = 10 * time.Second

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

// AuthOrgs lists the organizations of the signed-in person. It answers 204 when
// there is nothing to show: nobody is signed in, they are in no organization, or
// the sign-in service did not give the list, which the provider has logged.
func (h *Handler) AuthOrgs(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	me, _ := h.accountWithOrgs(w, r)
	if me == nil || len(me.Orgs) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	orgs := make([]orgEntry, len(me.Orgs))
	for i, o := range me.Orgs {
		orgs[i] = orgEntry{ID: o.ID, Name: o.Name, Slug: o.Slug}
	}
	currentID, _ := claimsOrgFromContext(r.Context())
	httpjson.Write(w, http.StatusOK, orgsResponse{Orgs: orgs, CurrentID: currentID})
}

// accountWithOrgs is BuildMe of the provider for a request that cannot be
// answered without the organizations, and so does not wait for them forever.
func (h *Handler) accountWithOrgs(w http.ResponseWriter, r *http.Request) (*oidc.Me, error) {
	ctx, cancel := context.WithTimeout(r.Context(), orgsTimeout)
	defer cancel()
	return h.auth.BuildMe(w, r.WithContext(ctx))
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
// the organization they chose. It answers the request when it returns false; a
// person who is signed in then stays so.
//
// The auth service issues a token for the org_id of /login. An empty org_id is
// the personal account, while an address without one would keep the last
// organization.
func (h *Handler) switchOrg(w http.ResponseWriter, r *http.Request) (redirect string, ok bool) {
	if h.auth == nil {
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
	if target != "" {
		if refused := h.membershipRefusal(w, r, target); refused != nil {
			refused.answer(w, r)
			return "", false
		}
	}
	h.auth.ClearSession(w)
	return "/login?org_id=" + target, true
}

// membershipRefusal returns why the user cannot switch to the organization, or
// nil when they are a member. The auth service would ignore another one without
// a word.
func (h *Handler) membershipRefusal(w http.ResponseWriter, r *http.Request, target string) *refusal {
	me, err := h.accountWithOrgs(w, r)
	switch {
	case me == nil:
		return &refusal{failure: failSignInRequired}
	case me.Orgs == nil && err != nil:
		return &refusal{failure: failOrgsUnavailable, cause: err}
	case !slices.ContainsFunc(me.Orgs, func(o oidc.OrgEntry) bool { return o.ID == target }):
		return &refusal{failure: failNotInOrg}
	}
	return nil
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

// claimsOrgFromContext reads the current org claim from a validated
// principal in ctx. Returns "" when no principal or no org context.
func claimsOrgFromContext(ctx context.Context) (string, bool) {
	c, ok := auth.PrincipalFromContext(ctx)
	if !ok || c == nil {
		return "", false
	}
	return c.OrgID, true
}
