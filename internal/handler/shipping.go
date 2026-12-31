// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// GetShipping answers with where the accepted work of the workspace is.
func (b *Board) GetShipping(w http.ResponseWriter, r *http.Request) {
	sources := b.Repositories(r.Context(), b.Record())
	tasks := b.Store.ListTasks(r.Context(), true)
	b.FollowPulls(r.Context(), sources, tasks)
	reply.JSON(w, http.StatusOK, shipping.Build(sources, core.WorkOfTasks(tasks)))
}

// shippingProposals has the repositories that say something else about how they
// ship than what is chosen for them.
//
//ts:export ShippingProposals
type shippingProposals struct {
	Proposals []shipping.Proposal `json:"proposals"`
	// Undecided is true while nobody has said how the workspace ships.
	Undecided bool `json:"undecided,omitzero"`
}

// GetShippingProposals answers with how the organization that sees the workspace ships,
// and how its repositories say that they do.
func (b *Board) GetShippingProposals(w http.ResponseWriter, r *http.Request) {
	ws := b.Record()
	answer := shippingProposals{Proposals: []shipping.Proposal{}, Undecided: ws.Shipping == (shipchoice.Shipping{}) && len(ws.ShippingOf) == 0}
	if p, differs := b.ProposalOfOrganization(r.Context(), ws); differs {
		answer.Proposals = append(answer.Proposals, p)
	}
	for _, source := range b.Repositories(r.Context(), ws) {
		if p, differs := source.Propose(r.Context(), ws.ShippingFor(source.Folder)); differs {
			answer.Proposals = append(answer.Proposals, p)
		}
	}
	reply.JSON(w, http.StatusOK, answer)
}

// MakeRelease makes a release of a commit that a person has chosen, with a tag or
// with the command of the repository.
func (b *Board) MakeRelease(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[shipping.ReleaseRequest](w, r)
	if !ok || !b.requireGitFolder(w, r, req.Folder) {
		return
	}
	result, refused := b.Release(r.Context(), req)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusOK, result)
}
