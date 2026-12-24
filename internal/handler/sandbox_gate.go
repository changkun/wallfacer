// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"log/slog"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// normalizeSandbox maps an arbitrary string to a canonical harness.ID,
// applying the same default logic as sandbox.Default (empty → Claude).
func normalizeSandbox(s string) harness.ID {
	return harness.DefaultFrom(s)
}

// sandboxUsable reports whether the given sandbox type can accept tasks.
// For Claude, it is always usable. For Codex, the check follows a priority
// chain: host auth (~/.codex/auth.json) > OPENAI_API_KEY > prior test pass.
// For Topos, it requires the model credential the in-process harness reads.
// Returns (usable, reason) where reason explains why it is not usable.
func (h *Handler) sandboxUsable(sb harness.ID) (bool, string) {
	s := sb.OrDefault()
	// Topos runs in-process on the env file's ANTHROPIC_API_KEY, the one
	// credential its model leg accepts (Runner.agenticModelConfig applies the
	// same rule when a task runs). The runner refuses a run without it, so the
	// harness is reported unusable with the sentence that refused task carries.
	if s == harness.Topos {
		if h.envFile == "" {
			return false, harness.ToposCredentialRequired
		}
		cfg, err := envconfig.Parse(h.envFile)
		if err != nil {
			// An unreadable env file yields no credential, as it does for
			// the runner; the cause is logged for the operator.
			slog.Warn("topos usability: read env configuration", "error", err)
			return false, harness.ToposCredentialRequired
		}
		if cfg.APIKey == "" {
			return false, harness.ToposCredentialRequired
		}
		return true, ""
	}
	// Claude sandbox is always usable (uses local OAuth or API key from env).
	if s != harness.Codex {
		return true, ""
	}
	// Check 1: host-level Codex auth cache (highest priority — no API key needed).
	hasHostAuth := false
	hostAuthReason := ""
	if h.runner != nil {
		hasHostAuth, hostAuthReason = h.runner.HostCodexAuthStatus(time.Now())
	}
	if hasHostAuth {
		return true, ""
	}
	// Check 2: explicit OPENAI_API_KEY in the env file.
	hasAPIKey := false
	if h.envFile != "" {
		cfg, err := envconfig.Parse(h.envFile)
		if err != nil {
			return false, "Codex unavailable: failed to read env configuration."
		}
		hasAPIKey = strings.TrimSpace(cfg.OpenAIAPIKey) != ""
	}
	if !hasAPIKey {
		reason := "Codex unavailable: configure OPENAI_API_KEY or sign in via host Codex auth cache (~/.codex/auth.json)."
		if strings.TrimSpace(hostAuthReason) != "" {
			reason += " Host auth status: " + hostAuthReason + "."
		}
		return false, reason
	}
	// Check 3: API key present but not yet validated — require a smoke test first.
	if !h.sandboxTestPassedState(harness.Codex) {
		return false, "Codex unavailable: its OpenAI API key has not been tested yet. Test Codex once, then try again."
	}
	return true, ""
}

// validateRequestedSandboxes checks that both the task-level sandbox and all
// per-activity sandbox overrides are usable. Returns the first failure reason.
func (h *Handler) validateRequestedSandboxes(taskSandbox harness.ID, byActivity map[store.SandboxActivity]harness.ID) error {
	if ok, reason := h.sandboxUsable(taskSandbox); !ok {
		return errors.New(reason)
	}
	for _, sandbox := range byActivity {
		if ok, reason := h.sandboxUsable(sandbox); !ok {
			return errors.New(reason)
		}
	}
	return nil
}
