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
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/apicontract"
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

// endpoint is what stands behind one route of the contract.
type endpoint struct {
	serve http.HandlerFunc
	// bodyLimit is how many bytes the request may carry, where largestBody does not fit.
	bodyLimit int64
}

// Mount adds the routes to mux. The pages at the same addresses are the
// console's, which is mounted by the caller. It panics on a route of the contract
// without an endpoint, and on an endpoint without a route, so neither gets past the
// first test or start.
func (s *Server) Mount(mux *http.ServeMux) {
	table := s.endpoints()
	for _, route := range apicontract.On(apicontract.Server) {
		p, ok := table[route.Name]
		if !ok {
			panic(fmt.Sprintf("server: the route %s (%s) has no endpoint", route.Name, route.FullPattern()))
		}
		mux.Handle(route.FullPattern(), s.guarded(p))
		delete(table, route.Name)
	}
	for name := range table {
		panic(fmt.Sprintf("server: the endpoint %s has no route", name))
	}
	// The contract has this address as one of the computer.
	mux.Handle("GET /api/live", until(s.open, live.Over(mux, s.fromOwnPage)))
}

// guarded returns the handler behind what holds for every route.
func (s *Server) guarded(p endpoint) http.Handler {
	return s.sites.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, cmp.Or(p.bodyLimit, largestBody))
		p.serve(w, withoutSecret(r))
	}))
}

// fromOwnPage reports whether no page of another site has made a request. By itself,
// the check lets every GET through as one that changes nothing.
func (s *Server) fromOwnPage(r *http.Request) bool {
	asked := r.Clone(r.Context())
	asked.Method = http.MethodPost
	return s.sites.Check(asked) == nil
}

// endpoints returns the endpoint of every route of the server by the route's name.
func (s *Server) endpoints() map[string]endpoint {
	table := map[string]endpoint{
		// Signing in.
		"ListSignInServices": {serve: s.listServices},
		"BeginSignIn":        {serve: s.leaveForService},
		"EndSignIn":          {serve: s.comeBack},
		"SignOut":            {serve: s.signOut},

		// The person who is signed in.
		"GetProfile":         {serve: s.person(s.showProfile)},
		"RenamePerson":       {serve: s.person(s.rename)},
		"ChooseOrganization": {serve: s.person(s.openOrganization)},
		"SignOutEverywhere":  {serve: s.person(s.signOutEverywhere)},
		"ListIdentities":     {serve: s.person(s.listIdentities)},
		"AddIdentity":        {serve: s.person(s.addIdentity)},
		"RemoveIdentity":     {serve: s.person(s.removeIdentity)},
		"ListComputers":      {serve: s.person(s.listComputers)},
		"RemoveComputer":     {serve: s.person(s.removeComputer)},
		"GetWaitingComputer": {serve: s.person(s.enteringCode(s.showWaitingComputer))},
		"ConfirmComputer":    {serve: s.person(s.enteringCode(s.confirmComputer))},
		"GetInvitation":      {serve: s.person(s.showInvitation)},
		"AcceptInvitation":   {serve: s.person(s.acceptInvitation)},

		// Organizations.
		"CreateOrganization":         {serve: s.person(s.createOrganization)},
		"RenameOrganization":         {serve: s.person(s.renameOrganization)},
		"StreamSharedWork":           {serve: s.person(s.streamBoard)},
		"SendRemark":                 {serve: s.person(s.remark)},
		"ListMembers":                {serve: s.person(s.listMembers)},
		"ChangeRole":                 {serve: s.person(s.changeRole)},
		"RemoveMember":               {serve: s.person(s.removeMember)},
		"GetOrganizationShipping":    {serve: s.person(s.showShipping)},
		"ChangeOrganizationShipping": {serve: s.person(s.changeShipping)},
		"GetRules":                   {serve: s.person(s.showRules)},
		"ChangeRules":                {serve: s.person(s.changeRules)},
		"GetSpending":                {serve: s.person(s.showSpending)},
		"ListInvitations":            {serve: s.person(s.listInvitations)},
		"Invite":                     {serve: s.person(s.invite)},
		"WithdrawInvitation":         {serve: s.person(s.withdrawInvitation)},

		// Computers that join or have joined.
		"AskToJoin":     {serve: s.askToJoin},
		"FetchToken":    {serve: s.fetchToken},
		"GetJoined":     {serve: s.showEdge},
		"LeaveServer":   {serve: s.leaveAsEdge},
		"ExchangeRules": {serve: s.giveRules},
		apicontract.FromComputer("GetOrganizationShipping"): {serve: s.showShippingToEdge},
	}
	maps.Copy(table, s.boardEndpoints())
	return table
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
