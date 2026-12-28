// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

func (s *Server) showShipping(w http.ResponseWriter, r *http.Request, who directory.Person) {
	s.answerShipping(w, r, who, r.PathValue("org"), failNotFound)
}

// showShippingToEdge is showShipping for a computer, of the organization that it joined.
func (s *Server) showShippingToEdge(w http.ResponseWriter, r *http.Request) {
	e, err := s.edge(r)
	if err != nil {
		refuse(w, r, err, failTokenInvalid)
		return
	}
	s.answerShipping(w, r, e.Person, e.Org.Slug, failTokenInvalid)
}

// answerShipping answers with how an organization ships. missing is the answer when the
// person is in no such organization.
func (s *Server) answerShipping(w http.ResponseWriter, r *http.Request, who directory.Person, org string, missing failure.Failure) {
	way, said, err := s.dir.Shipping(r.Context(), who.ID, org)
	if err != nil {
		refuse(w, r, err, missing)
		return
	}
	var answer shipchoice.OfOrganization
	if said {
		answer.Shipping = &way
	}
	reply.JSON(w, http.StatusOK, answer)
}

func (s *Server) changeShipping(w http.ResponseWriter, r *http.Request, who directory.Person) {
	body, ok := failure.Decode[shipchoice.OfOrganization](w, r)
	if !ok {
		return
	}
	err := s.dir.SetShipping(r.Context(), who.ID, r.PathValue("org"), body.Shipping)
	if f, wrong := shipchoice.Failure(err); wrong {
		f.Answer(w, r, err)
		return
	}
	done(w, r, err)
}
