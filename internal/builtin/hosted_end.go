// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"

	"latere.ai/x/sdk-go/latere"
	topos "latere.ai/x/topos/harness"
	"latere.ai/x/topos/machine"
	"latere.ai/x/topos/models"
	"latere.ai/x/topos/session"

	"latere.ai/x/wallfacer/internal/atlatere"
	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/harness"
)

// The sentences about latere.ai that are used more than once.
const (
	noCredit   = "The credit at latere.ai is used up. Add credit there."
	hostedBusy = "The agent of latere.ai is overloaded or does not answer."
	notLetIn   = "This computer has not allowed the agent of latere.ai. Allow it where latere devices connect runs, then try again."
)

// end returns how a turn has ended, for an agent that rests.
func (t *hosted) end(how session.SessionStatus) harness.Event {
	answer := session.FinalText(t.seen.entries, "")
	switch how.StopReason {
	case session.StopEndTurn, session.StopCompleted:
		return t.seen.with(harness.Event{Kind: harness.KindResult, Text: answer, StopReason: "end_turn"})
	case session.StopOutputLimit: // Wallfacer has it go on, here and in the next case
		return t.seen.with(harness.Event{Kind: harness.KindResult, Text: answer, StopReason: "max_tokens"})
	case session.StopTurnLimit:
		return t.seen.with(harness.Event{Kind: harness.KindResult, Text: answer, StopReason: "pause_turn"})
	}
	e := harness.Event{Kind: harness.KindError, StopReason: string(how.StopReason)}
	why := cmp.Or(t.seen.why, &session.SessionError{})
	e.Detail = why.Detail
	switch {
	case how.StopReason == session.StopBudget, models.SpendCode(why.Code):
		e.Text, e.Subtype = noCredit, harness.AccountLimit
	case how.StopReason == session.StopMachineWaiting && t.waits == session.MachineApproval, why.Code == machine.CodeRefused:
		e.Text = notLetIn
	case how.StopReason == session.StopMachineWaiting:
		e.Text = "This computer has lost its connection to latere.ai. Connect it, then try again."
	case how.StopReason == session.StopInterrupted:
		e.Text = "The agent was stopped at latere.ai."
	case how.StopReason == session.StopDenials:
		e.Text = "The agent stopped, because it was not allowed to do what it tried."
	case why.Code == topos.CodeModelBusy:
		e.Text, e.Subtype = hostedBusy, harness.AccountLimit
	default:
		e.Text = quoting("The agent stopped before it was done.", why.Message)
	}
	return t.seen.with(e)
}

// hostedFailed is the end of a run that could not begin or go on.
func hostedFailed(err error) harness.Event {
	e := harness.Event{Kind: harness.KindError}
	if refused, ok := errors.AsType[*latere.Error](err); ok {
		e.Detail = refused.Error()
		switch {
		case refused.Code == "session_ended":
			return failed(errLost)
		case refused.StatusCode == http.StatusUnauthorized:
			e.Text = "The sign-in at Latere was refused. Sign in again in Settings › Models."
		case refused.Code == "agents_not_enabled":
			e.Text = "This account cannot use the agent of latere.ai yet."
		case refused.Code == "agent_name_taken":
			e.Text = fmt.Sprintf("This account has an agent of its own with the name %s. Rename it at latere.ai, then try again.", hostedAgent)
		case refused.Code == machine.CodeRefused:
			e.Text = notLetIn
		case refused.StatusCode == http.StatusPaymentRequired, models.SpendCode(refused.Code):
			e.Text, e.Subtype = noCredit, harness.AccountLimit
		case refused.StatusCode == http.StatusTooManyRequests, refused.StatusCode >= http.StatusInternalServerError:
			e.Text, e.Subtype = hostedBusy, harness.AccountLimit
		default:
			e.Text = quoting("The agent of latere.ai could not start.", refused.Message)
		}
		return e
	}
	if problem, ok := errors.AsType[*atlatere.Problem](err); ok {
		e.Text = problem.Error()
		return e
	}
	switch {
	case errors.Is(err, errLost), errors.Is(err, context.Canceled), errors.Is(err, fs.ErrNotExist):
		return failed(err)
	case errors.Is(err, login.ErrNone), errors.Is(err, login.ErrEnded):
		e.Text, e.Subtype = "Nobody is signed in at Latere. Sign in in Settings › Models.", harness.NoKey
	case errors.Is(err, login.ErrNotGiven):
		e.Text = "This sign-in does not include the agent of latere.ai. Sign out, then sign in again."
	default:
		e.Text = "latere.ai cannot be reached."
	}
	e.Detail = err.Error()
	return e
}
