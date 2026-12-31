// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import "latere.ai/x/wallfacer/internal/failure"

var (
	failOrganizationUnknown = failure.New(failure.Unprocessable, "organization_not_joined",
		"This organization is not available on this computer. Choose another one.")
	failOrganizationNeeded = failure.New(failure.Conflict, "workspace_organization_needed",
		"Choose the owner of the new workspace: one of your organizations, or only you.")
	failOrganizationFixed = failure.New(failure.Conflict, "workspace_organization_fixed",
		"The owner cannot be changed while the workspace has a team board. Leave the board first.")
)
