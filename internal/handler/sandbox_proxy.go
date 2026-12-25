// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/auth"
)

// sandboxProxyPrefix is where the routes of the proxy begin.
const sandboxProxyPrefix = "/internal/sandbox-proxy/llm/"

// SandboxProxyConfig is everything the two trust-plane endpoints
// need from the environment. Populated by the CLI boot path from
// SANDBOX_PROXY_* env vars; left zero in local mode (handlers return
// 503 when disabled).
type SandboxProxyConfig struct {
	// Enabled flips the routes on. When false, handlers 503 with a
	// configuration-error message.
	Enabled bool
	// AnthropicKey / OpenAIKey are the upstream API keys the trust
	// plane substitutes for the sandbox's inbound placeholder
	// Authorization. v1 shares a single org-level key per provider;
	// per-user keys can layer on once the store carries them.
	AnthropicKey string
	OpenAIKey    string
}

// LoadSandboxProxyConfig reads the provider keys from the environment.
// Absent vars leave the field zero; Enabled is true when at least one
// provider key is set.
func LoadSandboxProxyConfig() SandboxProxyConfig {
	cfg := SandboxProxyConfig{
		AnthropicKey: os.Getenv("ANTHROPIC_API_KEY"),
		OpenAIKey:    os.Getenv("OPENAI_API_KEY"),
	}
	cfg.Enabled = cfg.AnthropicKey != "" || cfg.OpenAIKey != ""
	return cfg
}

// SandboxProxy is constructed once by the CLI boot path and holds the
// HTTP client plus config. The three trust-plane routes are methods
// on this struct.
type SandboxProxy struct {
	Cfg    SandboxProxyConfig
	Client *http.Client
	// Validator validates the inbound sandbox JWT. The JWT is issued
	// by auth with aud=wallfacer-sandbox-proxy; we additionally
	// require one of scp=llm:proxy / scp=github:token per route. Nil
	// means no validator is configured: an enabled proxy then rejects
	// every request (fail closed).
	Validator *jwt.Validator
}

// NewSandboxProxy constructs a trust-plane proxy from config and a
// JWT validator. A nil validator does not skip JWT checks: an enabled
// proxy without a validator rejects every request (fail closed).
// Local runs without credentials keep cfg.Enabled false and 503
// before any JWT check.
func NewSandboxProxy(cfg SandboxProxyConfig, v *jwt.Validator) *SandboxProxy {
	return &SandboxProxy{
		Cfg:       cfg,
		Client:    &http.Client{Timeout: 5 * time.Minute, Transport: otel.Transport(nil)},
		Validator: v,
	}
}

// llmEndpoint is one upstream inference endpoint the trust plane
// forwards: the method and the exact path under the provider root.
type llmEndpoint struct {
	method string
	path   string
}

// The proxy substitutes the org's provider key, so the reachable
// surface is pinned to inference. Everything else on the provider API
// (files, fine-tuning, batches, admin, billing) is refused: a sandbox
// must not be able to upload data, spend on training, or read account
// state with a key it never holds.
var (
	anthropicEndpoints = []llmEndpoint{
		{http.MethodPost, "/v1/messages"},
		{http.MethodPost, "/v1/messages/count_tokens"},
	}
	openaiEndpoints = []llmEndpoint{
		{http.MethodPost, "/v1/chat/completions"},
		{http.MethodPost, "/v1/responses"},
		{http.MethodPost, "/v1/embeddings"},
		{http.MethodGet, "/v1/models"},
	}
)

// allowedLLMEndpoint reports whether method+tail names an allowlisted
// endpoint. Exact match only: no prefixes, no trailing slash, so
// /v1/messages/../files cannot be smuggled past the list (ServeMux has
// already cleaned the path by the time it reaches the handler).
func allowedLLMEndpoint(list []llmEndpoint, method, tail string) bool {
	return slices.Contains(list, llmEndpoint{method: method, path: tail})
}

var (
	failProxyDisabled = newFailure(http.StatusServiceUnavailable, "sandbox_proxy_disabled",
		"This server passes no requests on to a model provider.")
	failProxyUnchecked = newFailure(http.StatusServiceUnavailable, "sandbox_proxy_without_sign_in",
		"This server cannot check who asks, so it passes nothing on. Set up its sign-in.")
	failProxyEndpoint = newFailure(http.StatusNotFound, "sandbox_proxy_endpoint_unknown",
		"This request is not one that is passed on to the provider.")
	failProxyNoKey = newFailure(http.StatusServiceUnavailable, "sandbox_proxy_without_key",
		"This server has no key for the provider.")
	failProxyUpstream = newFailure(http.StatusBadGateway, "sandbox_proxy_provider_unreachable",
		"The provider could not be reached. Try again.")
	failProxyToken = newFailure(http.StatusUnauthorized, "sandbox_proxy_token_invalid",
		"The request needs a valid token of this sandbox.")
	failProxyScope = newFailure(http.StatusForbidden, "sandbox_proxy_token_forbidden",
		"The token is not for this kind of request.")
)

// LLMAnthropic handles /internal/sandbox-proxy/llm/anthropic/... for
// the endpoints in anthropicEndpoints.
func (p *SandboxProxy) LLMAnthropic(w http.ResponseWriter, r *http.Request) {
	p.forwardLLM(w, r, "https://api.anthropic.com", p.Cfg.AnthropicKey,
		sandboxProxyPrefix+"anthropic", "llm:proxy", anthropicEndpoints,
		func(req *http.Request) {
			// Anthropic uses x-api-key, not Authorization.
			req.Header.Set("x-api-key", p.Cfg.AnthropicKey)
			req.Header.Set("anthropic-version", r.Header.Get("anthropic-version"))
			req.Header.Del("Authorization")
		})
}

// LLMOpenAI handles /internal/sandbox-proxy/llm/openai/... for the
// endpoints in openaiEndpoints.
func (p *SandboxProxy) LLMOpenAI(w http.ResponseWriter, r *http.Request) {
	p.forwardLLM(w, r, "https://api.openai.com", p.Cfg.OpenAIKey,
		sandboxProxyPrefix+"openai", "llm:proxy", openaiEndpoints,
		func(req *http.Request) {
			req.Header.Set("Authorization", "Bearer "+p.Cfg.OpenAIKey)
		})
}

// ---- internals ----

func (p *SandboxProxy) forwardLLM(
	w http.ResponseWriter,
	r *http.Request,
	upstream string,
	key string,
	trim string,
	scope string,
	allowed []llmEndpoint,
	mutateReq func(*http.Request),
) {
	if !p.Cfg.Enabled {
		fail(w, r, failProxyDisabled, nil)
		return
	}
	if _, ok := p.requireClaims(w, r, scope); !ok {
		return
	}
	tail := strings.TrimPrefix(r.URL.Path, trim)
	if !allowedLLMEndpoint(allowed, r.Method, tail) {
		fail(w, r, failProxyEndpoint, nil)
		return
	}
	if key == "" {
		fail(w, r, failProxyNoKey, nil)
		return
	}
	target, err := url.Parse(upstream + tail)
	if err != nil {
		fail(w, r, failInternal, err)
		return
	}
	target.RawQuery = r.URL.RawQuery

	req, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), r.Body)
	if err != nil {
		fail(w, r, failInternal, err)
		return
	}
	// Copy safe headers from the caller, then let the mutate hook
	// overwrite credentials.
	for k, vs := range r.Header {
		switch strings.ToLower(k) {
		case "host", "content-length",
			"connection", "proxy-connection", "keep-alive",
			"transfer-encoding", "upgrade", "trailer", "te":
			continue
		}
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	mutateReq(req)

	resp, err := p.Client.Do(req)
	if err != nil {
		fail(w, r, failProxyUpstream, err)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	// Flush chunks for streaming responses.
	if flusher, ok := w.(http.Flusher); ok {
		buf := make([]byte, 4096)
		for {
			n, rerr := resp.Body.Read(buf)
			if n > 0 {
				if _, werr := w.Write(buf[:n]); werr != nil {
					return
				}
				flusher.Flush()
			}
			if rerr != nil {
				return
			}
		}
	}
	_, _ = io.Copy(w, resp.Body)
}

// requireClaims validates the inbound JWT and the required scope.
// A nil validator fails closed: the proxy cannot establish who is
// calling, so it rejects instead of accepting the request as
// anonymous-but-authorized.
func (p *SandboxProxy) requireClaims(w http.ResponseWriter, r *http.Request, scope string) (*jwt.Claims, bool) {
	if p.Validator == nil {
		fail(w, r, failProxyUnchecked, nil)
		return nil, false
	}
	tok, ok := auth.BearerToken(r.Header.Get("Authorization"))
	if !ok {
		fail(w, r, failProxyToken, errors.New("no bearer token"))
		return nil, false
	}
	claims, err := p.Validator.Validate(tok)
	if err != nil {
		fail(w, r, failProxyToken, err)
		return nil, false
	}
	if !slices.Contains(claims.Aud, "wallfacer-sandbox-proxy") {
		fail(w, r, failProxyScope, errors.New("the audience is another"))
		return nil, false
	}
	if !slices.Contains(proxyScopes(tok), scope) {
		fail(w, r, failProxyScope, fmt.Errorf("the scope %s is missing", scope))
		return nil, false
	}
	return claims, true
}

// proxyScopes reads the scp claim from an already verified sandbox-proxy token.
// The token carries wallfacer's own scope vocabulary, decoded from the verified
// payload rather than off the family Identity, which carries no scope (identity
// rule R9). Validate checked the signature above. The decode goes through the
// one shared helper so the scp claim is read in a single place.
func proxyScopes(raw string) []string {
	return jwt.Scopes(raw)
}
