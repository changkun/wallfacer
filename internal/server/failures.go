// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"errors"
	"net/http"
	"slices"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/server/directory"
)

var (
	failNotFound = failure.New(http.StatusNotFound, "not_found",
		"This does not exist, or you have no access to it.")
	failNotOwner = failure.New(http.StatusForbidden, "owner_required",
		"Only an owner of the organization can do this.")
	failLastOwner = failure.New(http.StatusConflict, "last_owner",
		"The organization needs an owner. Make somebody else an owner first.")
	failName = failure.New(http.StatusBadRequest, "name_invalid",
		"Enter a name of at most 80 characters.")
	failRole = failure.New(http.StatusBadRequest, "role_unknown",
		"This role does not exist. A member is an owner or a member.")
	failLastIdentity = failure.New(http.StatusConflict, "last_identity",
		"This is the only way you sign in. Add another one first.")
	failServiceUnknown = failure.New(http.StatusNotFound, "sign_in_service_unknown",
		"This server does not offer this way to sign in.")
	failServiceUnavailable = failure.New(http.StatusBadGateway, "sign_in_service_unavailable",
		"The sign-in service does not answer. Try again in a moment.")
	failInvitationOver = failure.New(http.StatusNotFound, "invitation_over",
		"This invitation was used, withdrawn or is older than seven days. Ask for a new one.")
	failTooManyInvitations = failure.New(http.StatusConflict, "too_many_invitations",
		"The organization has 200 open invitations, and that is the limit. Withdraw one that nobody needs.")
	failTooManyOrganizations = failure.New(http.StatusConflict, "too_many_organizations",
		"You own 50 organizations, and that is the limit. Make somebody else the owner of one, then leave it.")
	failCodeOver = failure.New(http.StatusNotFound, "join_code_over",
		"No computer waits with this code. A code works for ten minutes. Start again on the computer.")
	failTooManyCodes = failure.New(http.StatusTooManyRequests, "too_many_codes",
		"You entered too many codes that do not work. Try again in ten minutes.")
	failJoinOver = failure.New(http.StatusGone, "join_over",
		"Nobody confirmed the code in time. Start again.")
	failTooManyJoins = failure.New(http.StatusServiceUnavailable, "too_many_joins",
		"Too many computers wait for a confirmation. Try again in ten minutes.")
	failRemark = failure.New(http.StatusBadRequest, "message_invalid",
		"Write a message of at most 2,000 characters.")
	failNotShown = failure.New(http.StatusNotFound, "task_not_shown",
		"This task is not shown any more, so nobody got the message.")
	failNotArrived = failure.New(http.StatusGatewayTimeout, "message_not_arrived",
		"The computer that has the task does not answer, so the message may not have arrived. Try again in a moment.")
	failRulesChanged = failure.New(http.StatusConflict, "rules_changed",
		"Somebody else has changed the rules meanwhile. Load the page again and repeat your change.")
	failTokenInvalid = failure.New(http.StatusUnauthorized, "edge_token_invalid",
		"This computer is no longer connected. Sign in again.")
)

// A reason is why something was refused, and what a person is told about it.
type reason struct {
	err  error
	fail failure.Failure
}

// reasons are the answers to what the directory refuses, beside ErrNotFound.
var reasons = []reason{
	{directory.ErrNotOwner, failNotOwner},
	{directory.ErrLastOwner, failLastOwner},
	{directory.ErrLastIdentity, failLastIdentity},
	{directory.ErrName, failName},
	{directory.ErrTooManyWaiting, failTooManyJoins},
	{directory.ErrTooManyOrganizations, failTooManyOrganizations},
	{directory.ErrTooManyInvitations, failTooManyInvitations},
	{directory.ErrRulesChanged, failRulesChanged},
}

// refuse answers a request that failed with err. missing is the answer when what
// was asked for is not there.
func refuse(w http.ResponseWriter, r *http.Request, err error, missing failure.Failure) {
	if errors.Is(err, directory.ErrNotFound) {
		missing.Answer(w, r, nil)
		return
	}
	for _, reason := range slices.Concat(reasons, boardReasons) {
		if errors.Is(err, reason.err) {
			reason.fail.Answer(w, r, nil)
			return
		}
	}
	failure.Internal.AnswerStranger(w, r, err)
}
