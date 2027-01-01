// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"errors"
	"net/http"

	"latere.ai/x/wallfacer/internal/atlatere"
	"latere.ai/x/wallfacer/internal/atlatere/connection"
	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failConnectNoCommand = failure.New(failure.Unprocessable, "latere_command_missing",
		"The latere command is not installed.")
	failConnectAsksFirst = failure.New(failure.Unprocessable, "latere_asks_first",
		"This computer asks before each session at latere.ai starts. Run “latere devices policy --session-start allow”, then try again.")
	failConnectTooMany = failure.New(failure.Unprocessable, "latere_too_many_computers",
		"This account has no room for another computer. Remove one at latere.ai, then try again.")
	failConnect = failure.New(failure.Upstream, "latere_not_connected",
		"This computer could not be connected to latere.ai. Run “latere devices connect” in a terminal to see why.")
	failConnectNotSaved = failure.New(failure.Fault, "latere_connection_not_saved",
		"The setting could not be saved. Check the permissions of the settings file.")
)

// latereRoutes answers the console about the connection of this computer to latere.ai.
type latereRoutes struct {
	keeper  *connection.Keeper
	envFile string
}

// latereConnection is what has come of it.
//
//ts:export LatereConnection
type latereConnection struct {
	// Terms are what the person has to agree to first. Nothing has changed while there are any.
	Terms *atlatere.Terms `json:"terms,omitempty"`
}

// ConnectLatere handles PUT /api/latere/connection.
func (l latereRoutes) ConnectLatere(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[struct {
		On      bool   `json:"on"`
		Consent string `json:"consent"`
	}](w, r)
	if !ok {
		return
	}
	if req.On {
		terms, err := l.keeper.Connect(r.Context(), req.Consent)
		if err != nil {
			whyNotConnected(err).Answer(w, r, err)
			return
		}
		if terms != nil {
			reply.JSON(w, http.StatusOK, latereConnection{Terms: terms})
			return
		}
	}
	value := map[bool]string{true: "true"}[req.On]
	if err := envconfig.Update(l.envFile, envconfig.Updates{ConnectLatere: &value}); err != nil {
		if req.On { // else the next start would end what the person sees as switched on
			l.keeper.Stop()
		}
		failConnectNotSaved.Answer(w, r, err)
		return
	}
	if !req.On {
		l.keeper.Stop()
	}
	reply.JSON(w, http.StatusOK, latereConnection{})
}

func whyNotConnected(err error) failure.Failure {
	refused, _ := errors.AsType[*atlatere.RefusedError](err)
	switch {
	case errors.Is(err, login.ErrNone):
		return failure.SignInRequired
	case errors.Is(err, connection.ErrNoCommand):
		return failConnectNoCommand
	case errors.Is(err, atlatere.ErrAsksFirst):
		return failConnectAsksFirst
	case refused != nil && refused.Code == "device_limit":
		return failConnectTooMany
	}
	return failConnect
}
