// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/slack"
)

var (
	failSlackAddress = failure.New(http.StatusBadRequest, "slack_address_wrong",
		"Enter a Slack webhook URL. It starts with https://hooks.slack.com/services/.")
	failSlackRefused = failure.New(http.StatusUnprocessableEntity, "slack_address_refused",
		"Slack rejected this webhook URL. Copy it again, or create a new one.")
	failSlackUnavailable = failure.New(http.StatusBadGateway, "slack_unavailable",
		"Slack is not responding. Try again in a few minutes.")
	failSlackNotRead = failure.New(http.StatusInternalServerError, "slack_connection_not_read",
		"The Slack connection could not be read. See the server log.")
	failSlackNotSaved = failure.New(http.StatusInternalServerError, "slack_not_saved",
		"The webhook URL could not be saved. See the server log.")
	failSlackNotDisconnected = failure.New(http.StatusInternalServerError, "slack_not_disconnected",
		"Slack could not be disconnected. See the server log.")
)

// tellAway has the person told over connection while they are away. What it returns has to
// run.
func (e *Edge) tellAway(connection *slack.Connection) *notice.Away {
	e.slack = slackRoutes{connection}
	away := notice.NewAway(messenger{over: connection, crier: e.agenda.crier, link: func(n notice.Notice) string { return e.devices.link(n) }})
	e.agenda.crier.Follow(away)
	return away
}

// messenger sends over Slack, and tells the person at the computer when that has ended.
type messenger struct {
	over  *slack.Connection
	crier *notice.Crier
	link  func(notice.Notice) string // to the page that it is about
}

func (m messenger) Send(ctx context.Context, notices []notice.Notice) error {
	err := m.over.Send(ctx, notices, m.link)
	if errors.Is(err, slack.ErrEnded) {
		m.crier.Say(ctx, notice.Notice{Title: "Slack no longer takes messages", Text: "Connect it again to be told while you are away", Path: "/settings?tab=notifications"})
		return errors.Join(err, notice.ErrRefused)
	}
	return err
}

// slackRoutes answers the console about the connection to Slack.
type slackRoutes struct{ connection *slack.Connection }

// SlackConnection handles GET /api/slack.
func (s slackRoutes) SlackConnection(w http.ResponseWriter, r *http.Request) {
	status, err := s.connection.Status()
	if err != nil {
		failSlackNotRead.Answer(w, r, err)
		return
	}
	reply.JSON(w, http.StatusOK, status)
}

// SlackConnect handles PUT /api/slack. The address is a secret and is in no answer.
func (s slackRoutes) SlackConnect(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[struct {
		Address string `json:"address"`
	}](w, r)
	if !ok {
		return
	}
	status, err := s.connection.Connect(r.Context(), strings.TrimSpace(req.Address))
	switch {
	case err == nil:
		reply.JSON(w, http.StatusOK, status)
	case errors.Is(err, slack.ErrAddress):
		failSlackAddress.Answer(w, r, err)
	case errors.Is(err, slack.ErrEnded), errors.Is(err, notice.ErrRefused):
		failSlackRefused.Answer(w, r, err)
	case errors.Is(err, slack.ErrNotKept):
		failSlackNotSaved.Answer(w, r, err)
	default:
		failSlackUnavailable.Answer(w, r, err)
	}
}

// SlackDisconnect handles DELETE /api/slack.
func (s slackRoutes) SlackDisconnect(w http.ResponseWriter, r *http.Request) {
	if err := s.connection.Disconnect(); err != nil {
		failSlackNotDisconnected.Answer(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
