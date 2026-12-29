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
		"This was not found, or you have no access to it.")
	failNotOwner = failure.New(http.StatusForbidden, "owner_required",
		"Only an owner of the organization can do this.")
	failLastOwner = failure.New(http.StatusConflict, "last_owner",
		"An organization needs at least one owner. Make another member an owner first.")
	failName = failure.New(http.StatusBadRequest, "name_invalid",
		"Enter a name of at most 80 characters.")
	failRole = failure.New(http.StatusBadRequest, "role_unknown",
		"Choose the role owner or member.")
	failLastIdentity = failure.New(http.StatusConflict, "last_identity",
		"This is your only sign-in method. Add another one first.")
	failServiceUnknown = failure.New(http.StatusNotFound, "sign_in_service_unknown",
		"This server does not support this sign-in method.")
	failServiceUnavailable = failure.New(http.StatusBadGateway, "sign_in_service_unavailable",
		"The sign-in service is not responding. Try again in a moment.")
	failInvitationOver = failure.New(http.StatusNotFound, "invitation_over",
		"This invitation was used, revoked or has expired. Ask for a new one.")
	failTooManyInvitations = failure.New(http.StatusConflict, "too_many_invitations",
		"The limit of 200 open invitations is reached. Revoke one first.")
	failTooManyOrganizations = failure.New(http.StatusConflict, "too_many_organizations",
		"The limit of 50 organizations is reached. Transfer one to another owner first.")
	failCodeOver = failure.New(http.StatusNotFound, "join_code_over",
		"This code is wrong or has expired. Start again on the computer.")
	failTooManyCodes = failure.New(http.StatusTooManyRequests, "too_many_codes",
		"Too many wrong codes. Try again in ten minutes.")
	failJoinOver = failure.New(http.StatusGone, "join_over",
		"The code has expired. Start again.")
	failTooManyJoins = failure.New(http.StatusServiceUnavailable, "too_many_joins",
		"Too many computers are waiting for confirmation. Try again in ten minutes.")
	failRemark = failure.New(http.StatusBadRequest, "message_invalid",
		"Enter a message of at most 2,000 characters.")
	failNotShown = failure.New(http.StatusNotFound, "task_not_shown",
		"This task is no longer available. The message was not sent.")
	failNotArrived = failure.New(http.StatusGatewayTimeout, "message_not_arrived",
		"The computer with this task is not responding. The message may not have arrived. Try again in a moment.")
	failRulesChanged = failure.New(http.StatusConflict, "rules_changed",
		"Someone else changed the rules. Reload the page and make your change again.")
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
