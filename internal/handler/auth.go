// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/oauth"
)

var (
	failSignInProviderUnknown = newFailure(http.StatusNotFound, "provider_unknown",
		"Wallfacer cannot sign in to this provider.")
	failSignInPort = newFailure(http.StatusConflict, "sign_in_port_in_use",
		"The sign-in needs a port that another program on this computer uses. End that program, for example an agent that is signing in, and try again.")
)

// StartOAuth begins an OAuth authorization flow for the given provider.
func (h *Handler) StartOAuth(w http.ResponseWriter, r *http.Request) {
	authorizeURL, err := h.oauthManager.Start(r.Context(), r.PathValue("provider"))
	switch {
	case errors.Is(err, oauth.ErrUnknownProvider):
		fail(w, r, failSignInProviderUnknown, err)
	case errors.Is(err, oauth.ErrNoPort):
		fail(w, r, failSignInPort, err)
	case err != nil:
		fail(w, r, failInternal, err)
	default:
		httpjson.Write(w, http.StatusOK, map[string]string{"authorize_url": authorizeURL})
	}
}

// OAuthStatus returns the current status of the OAuth flow for a provider.
func (h *Handler) OAuthStatus(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("provider")
	status := h.oauthManager.Status(name)
	httpjson.Write(w, http.StatusOK, status)
}

// CancelOAuth aborts an in-progress OAuth flow for a provider.
func (h *Handler) CancelOAuth(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("provider")
	h.oauthManager.Cancel(name)
	w.WriteHeader(http.StatusNoContent)
}

// newOAuthTokenWriter returns a TokenWriter that persists tokens to the env file.
func newOAuthTokenWriter(envFile string) oauth.TokenWriter {
	return func(envKey, token string) error {
		var u envconfig.Updates
		switch envKey {
		case "CLAUDE_CODE_OAUTH_TOKEN":
			u.OAuthToken = &token
		case "OPENAI_API_KEY":
			u.OpenAIAPIKey = &token
		default:
			// Unknown key — write via OAuthToken as a generic fallback.
			u.OAuthToken = &token
		}
		return envconfig.Update(envFile, u)
	}
}
