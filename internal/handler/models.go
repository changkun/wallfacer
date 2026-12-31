// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failAccountUnknown = failure.New(failure.Unprocessable, "settings_account_unknown",
		"This account was not found. Choose one from the list.")
	failAccountNotTested = failure.New(failure.Fault, "settings_not_tested",
		"The test could not be started. See the server log.")
)

const accountQuestion = "This is a check whether you can be reached. Reply with PASS."

// TestAccount asks an agent of an account a short question, with what was entered or else
// with what is saved, and answers whether it works. No task is made for it.
func (h *Handler) TestAccount(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[core.AccountToTest](w, r)
	if !ok {
		return
	}
	if !req.Account.IsKnown() {
		fail(w, r, failAccountUnknown, nil)
		return
	}
	if !settingsURL(w, r, "base_url", req.BaseURL) || !settingsURL(w, r, "openai_base_url", req.OpenAIBaseURL) || !settingsURL(w, r, "latere_base_url", req.LatereBaseURL) {
		return
	}
	minutes := 3
	if req.Minutes != nil {
		minutes = *req.Minutes
	}
	if minutes < 1 {
		failWith(w, r, failSettingsNumber, nil, map[string]any{"field": "minutes", "min": 1})
		return
	}
	entered, err := h.SettingsWith(req)
	if err != nil {
		fail(w, r, failAccountNotTested, err)
		return
	}
	defer envconfig.RemoveTestFile(entered)
	settings, err := envconfig.Parse(entered)
	if err != nil {
		fail(w, r, failAccountNotTested, err)
		return
	}
	tested := h.AccessTo(req.Account, settings)

	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(minutes)*time.Minute)
	defer cancel()
	check, err := h.Runner.CheckAccount(ctx, req.Account, entered, accountQuestion)
	resp := core.AccountTestResult{Works: err == nil && check.Verdict == hooks.Passed, Answer: check.Answer, At: time.Now()}
	var missing *harness.NotInstalledError
	switch {
	case errors.As(err, &missing) && missing.Program.Command == "":
		resp.Answer = missing.Advice()
	case errors.As(err, &missing):
		resp.Answer = fmt.Sprintf("The command %s was not found. Install it, or set %s to its path, then try again.", missing.Program.Command, missing.Program.Setting)
	case err != nil && (errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil):
		resp.Answer = fmt.Sprintf("The agent did not respond within %d min. Check its sign-in and the network, then try again.", minutes)
	case err != nil:
		resp.Answer = err.Error()
	}
	// A person who has left did not wait for the answer, and a program that is not there says
	// nothing about the account.
	if r.Context().Err() == nil && missing == nil {
		h.KeepCheck(req.Account, tested, resp)
	}
	reply.JSON(w, http.StatusOK, resp)
}
