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

package edge

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/failure"
)

// orgsTimeout is how long a request about the organizations waits for the
// sign-in service.
const orgsTimeout = 10 * time.Second

var (
	failOrgsUnavailable = failure.New(http.StatusBadGateway, "organizations_unavailable",
		"The sign-in service did not answer. Wait a moment, then switch again.")
	failNotInOrg = failure.New(http.StatusForbidden, "organization_not_member",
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
func (a *accountRoutes) AuthOrgs(w http.ResponseWriter, r *http.Request) {
	if a.provider == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	me, _ := a.accountWithOrgs(w, r)
	if me == nil || len(me.Orgs) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	orgs := make([]orgEntry, len(me.Orgs))
	for i, o := range me.Orgs {
		orgs[i] = orgEntry{ID: o.ID, Name: o.Name, Slug: o.Slug}
	}
	answer := orgsResponse{Orgs: orgs}
	if who, ok := auth.PrincipalFromContext(r.Context()); ok {
		answer.CurrentID = who.OrgID
	}
	httpjson.Write(w, http.StatusOK, answer)
}

// accountWithOrgs is BuildMe of the provider for a request that cannot be
// answered without the organizations, and so does not wait for them forever.
func (a *accountRoutes) accountWithOrgs(w http.ResponseWriter, r *http.Request) (*oidc.Me, error) {
	ctx, cancel := context.WithTimeout(r.Context(), orgsTimeout)
	defer cancel()
	return a.provider.BuildMe(w, r.WithContext(ctx))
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
func (a *accountRoutes) switchOrg(w http.ResponseWriter, r *http.Request) (redirect string, ok bool) {
	if a.provider == nil {
		failSignInNotConfigured.Answer(w, r, nil)
		return "", false
	}
	if a.redirectSignInUnavailable(w, r) {
		return "", false
	}
	req, ok := failure.Decode[switchOrgRequest](w, r)
	if !ok {
		return "", false
	}
	target := strings.TrimSpace(req.OrgID)
	if target != "" && a.refuseOutsider(w, r, target) {
		return "", false
	}
	a.provider.ClearSession(w)
	return "/login?org_id=" + target, true
}

// refuseOutsider answers the request and returns true, unless the person is a
// member of the organization. The auth service would ignore another one without a
// word.
func (a *accountRoutes) refuseOutsider(w http.ResponseWriter, r *http.Request, organization string) bool {
	me, err := a.accountWithOrgs(w, r)
	switch {
	case me == nil:
		failure.SignInRequired.Answer(w, r, nil)
	case me.Orgs == nil && err != nil:
		failOrgsUnavailable.Answer(w, r, err)
	case !slices.ContainsFunc(me.Orgs, func(o oidc.OrgEntry) bool { return o.ID == organization }):
		failNotInOrg.Answer(w, r, nil)
	default:
		return false
	}
	return true
}

// SwitchOrg switches the organization (POST /api/me/switch-org) and answers with
// the address the browser has to open.
func (a *accountRoutes) SwitchOrg(w http.ResponseWriter, r *http.Request) {
	if redirect, ok := a.switchOrg(w, r); ok {
		httpjson.Write(w, http.StatusOK, switchOrgResponse{Redirect: redirect})
	}
}

// PatchAuthMe does the same under an older address (PATCH /api/auth/me), with
// another name for the field.
func (a *accountRoutes) PatchAuthMe(w http.ResponseWriter, r *http.Request) {
	if redirect, ok := a.switchOrg(w, r); ok {
		httpjson.Write(w, http.StatusOK, patchAuthMeResponse{RedirectURL: redirect})
	}
}
