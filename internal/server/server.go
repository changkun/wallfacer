// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package server is the part of Wallfacer where people meet: it signs them in,
// and knows their organizations and the computers they work on. It runs no agent
// and holds no code.
//
// What a person may do is decided in the directory at each request. This package
// says who asks, and turns the answers into HTTP.
package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/live"
	"latere.ai/x/wallfacer/internal/server/boards"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/signin"
)

// A Server answers the requests about people and organizations.
type Server struct {
	dir      *directory.Directory
	services []signin.Service
	base     string // address of this server, without a slash at the end
	secure   bool   // the browser reaches it over TLS
	sites    *http.CrossOriginProtection
	codes    codeTries
	board    *teamBoard
	boards   *boards.Boards
	open     context.Context // until the server stops
}

// New returns a server that people reach at address and that signs them in
// through services, with the boards that they share. Its streams end with ctx.
func New(ctx context.Context, dir *directory.Directory, shared *boards.Boards, services []signin.Service, address string) (*Server, error) {
	base, err := joining.ServerAddress(address)
	if err != nil {
		return nil, err
	}
	s := &Server{
		dir: dir, services: services, base: base, secure: strings.HasPrefix(base, "https://"),
		sites: http.NewCrossOriginProtection(), board: newTeamBoard(), boards: shared, open: ctx,
	}
	// A proxy in front can pass requests on under a name of its own.
	if err := s.sites.AddTrustedOrigin(s.base); err != nil {
		return nil, err
	}
	s.sites.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		failure.ForeignOrigin.Answer(w, r, nil)
	}))
	go s.passBoardNews()
	return s, nil
}

// largestBody is more than any request here needs that is not about a task.
const largestBody = 64 << 10

// Mount adds the routes to mux. The pages at the same addresses are the
// console's, which is mounted by the caller.
func (s *Server) Mount(mux *http.ServeMux) {
	s.mount(mux, s.routes(), largestBody)
	s.mount(mux, s.boardRoutes(), largestText)
	s.mount(mux, s.forBoth(map[string]ofBoards{"POST /boards/{board}/files": s.keepFile}), attachment.MostBytes)
	s.mount(mux, map[string]http.HandlerFunc{"PUT /api/edge/boards/{board}/notes/{note}": s.computer(s.putNote)}, largestNote)
	mux.Handle("GET /api/live", until(s.open, live.Over(mux, s.fromOwnPage)))
}

func (s *Server) mount(mux *http.ServeMux, routes map[string]http.HandlerFunc, largest int64) {
	for pattern, handle := range routes {
		mux.Handle(pattern, s.sites.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			r.Body = http.MaxBytesReader(w, r.Body, largest)
			handle(w, withoutSecret(r))
		})))
	}
}

// fromOwnPage reports whether no page of another site has made a request. By itself,
// the check lets every GET through as one that changes nothing.
func (s *Server) fromOwnPage(r *http.Request) bool {
	asked := r.Clone(r.Context())
	asked.Method = http.MethodPost
	return s.sites.Check(asked) == nil
}

func (s *Server) routes() map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"GET /api/signin":                s.listServices,
		"GET /signin/{service}":          s.leaveForService,
		"GET /signin/{service}/callback": s.comeBack,
		"POST /api/signout":              s.signOut,

		"GET /api/me/profile":            s.person(s.showProfile),
		"PATCH /api/me/profile":          s.person(s.rename),
		"PUT /api/me/organization":       s.person(s.openOrganization),
		"DELETE /api/me/sessions":        s.person(s.signOutEverywhere),
		"GET /api/me/identities":         s.person(s.listIdentities),
		"POST /api/me/identities":        s.person(s.addIdentity),
		"DELETE /api/me/identities/{id}": s.person(s.removeIdentity),
		"GET /api/me/computers":          s.person(s.listComputers),
		"DELETE /api/me/computers/{id}":  s.person(s.removeComputer),
		"GET /api/connect/{code}":        s.person(s.enteringCode(s.showWaitingComputer)),
		"POST /api/connect/{code}":       s.person(s.enteringCode(s.confirmComputer)),
		"GET /api/invitations/{secret}":  s.person(s.showInvitation),
		"POST /api/invitations/{secret}": s.person(s.acceptInvitation),

		"POST /api/o":                          s.person(s.createOrganization),
		"GET /api/o/{org}/board":               s.person(s.streamBoard),
		"POST /api/o/{org}/board/remarks":      s.person(s.remark),
		"PATCH /api/o/{org}":                   s.person(s.renameOrganization),
		"GET /api/o/{org}/members":             s.person(s.listMembers),
		"PATCH /api/o/{org}/members/{person}":  s.person(s.changeRole),
		"DELETE /api/o/{org}/members/{person}": s.person(s.removeMember),
		"GET /api/o/{org}/shipping":            s.person(s.showShipping),
		"PUT /api/o/{org}/shipping":            s.person(s.changeShipping),
		"GET /api/o/{org}/rules":               s.person(s.showRules),
		"PUT /api/o/{org}/rules":               s.person(s.changeRules),
		"GET /api/o/{org}/spending":            s.person(s.showSpending),
		"GET /api/o/{org}/invitations":         s.person(s.listInvitations),
		"POST /api/o/{org}/invitations":        s.person(s.invite),
		"DELETE /api/o/{org}/invitations/{id}": s.person(s.withdrawInvitation),

		"POST /api/edge/join":    s.askToJoin,
		"POST /api/edge/token":   s.fetchToken,
		"GET /api/edge":          s.showEdge,
		"GET /api/edge/shipping": s.showShippingToEdge,
		"PUT /api/edge/rules":    s.giveRules,
		"DELETE /api/edge":       s.leaveAsEdge,
	}
}

// person passes on requests of somebody who is signed in.
func (s *Server) person(handle func(http.ResponseWriter, *http.Request, directory.Person)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		who, err := s.signedIn(r)
		if errors.Is(err, directory.ErrNotFound) {
			failure.SignInRequired.Answer(w, r, nil)
			return
		}
		if err != nil {
			failure.Internal.AnswerStranger(w, r, err)
			return
		}
		handle(w, r, who)
	}
}

// service returns the sign-in service with an id.
func (s *Server) service(id string) (signin.Service, bool) {
	i := slices.IndexFunc(s.services, func(v signin.Service) bool { return v.ID == id })
	if i < 0 {
		return signin.Service{}, false
	}
	return s.services[i], true
}
