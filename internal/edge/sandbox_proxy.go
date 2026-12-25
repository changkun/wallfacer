// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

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
	"latere.ai/x/wallfacer/internal/failure"
)

// sandboxProxyPrefix is where the routes of the proxy begin.
const sandboxProxyPrefix = "/internal/sandbox-proxy/llm/"

// sandboxProxyConfig holds the provider keys of the proxy. Without one the
// routes answer 503.
type sandboxProxyConfig struct {
	// Enabled is true when at least one key is set.
	Enabled bool
	// AnthropicKey / OpenAIKey are the upstream API keys the trust
	// plane substitutes for the sandbox's inbound placeholder
	// Authorization. v1 shares a single org-level key per provider;
	// per-user keys can layer on once the store carries them.
	AnthropicKey string
	OpenAIKey    string
}

// loadSandboxProxyConfig reads the provider keys from the environment.
// Absent vars leave the field zero; Enabled is true when at least one
// provider key is set.
func loadSandboxProxyConfig() sandboxProxyConfig {
	cfg := sandboxProxyConfig{
		AnthropicKey: os.Getenv("ANTHROPIC_API_KEY"),
		OpenAIKey:    os.Getenv("OPENAI_API_KEY"),
	}
	cfg.Enabled = cfg.AnthropicKey != "" || cfg.OpenAIKey != ""
	return cfg
}

// sandboxProxy is constructed once by the CLI boot path and holds the
// HTTP client plus config. Its two routes, one per provider, are methods
// on this struct.
type sandboxProxy struct {
	Cfg    sandboxProxyConfig
	Client *http.Client
	// Validator validates the inbound sandbox JWT. The JWT is issued
	// by auth with aud=wallfacer-sandbox-proxy; we additionally
	// require scp=llm:proxy. Nil
	// means no validator is configured: an enabled proxy then rejects
	// every request (fail closed).
	Validator *jwt.Validator
}

// newSandboxProxy constructs a trust-plane proxy from config and a
// JWT validator. A nil validator does not skip JWT checks: an enabled
// proxy without a validator rejects every request (fail closed).
// Local runs without credentials keep cfg.Enabled false and 503
// before any JWT check.
func newSandboxProxy(cfg sandboxProxyConfig, v *jwt.Validator) *sandboxProxy {
	return &sandboxProxy{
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
	failProxyDisabled = failure.New(http.StatusServiceUnavailable, "sandbox_proxy_disabled",
		"This server passes no requests on to a model provider.")
	failProxyUnchecked = failure.New(http.StatusServiceUnavailable, "sandbox_proxy_without_sign_in",
		"This server cannot check who asks, so it passes nothing on. Set up its sign-in.")
	failProxyEndpoint = failure.New(http.StatusNotFound, "sandbox_proxy_endpoint_unknown",
		"This request is not one that is passed on to the provider.")
	failProxyNoKey = failure.New(http.StatusServiceUnavailable, "sandbox_proxy_without_key",
		"This server has no key for the provider.")
	failProxyUpstream = failure.New(http.StatusBadGateway, "sandbox_proxy_provider_unreachable",
		"The provider could not be reached. Try again.")
	failProxyToken = failure.New(http.StatusUnauthorized, "sandbox_proxy_token_invalid",
		"The request needs a valid token of this sandbox.")
	failProxyScope = failure.New(http.StatusForbidden, "sandbox_proxy_token_forbidden",
		"The token is not for this kind of request.")
)

// LLMAnthropic handles /internal/sandbox-proxy/llm/anthropic/... for
// the endpoints in anthropicEndpoints.
func (p *sandboxProxy) LLMAnthropic(w http.ResponseWriter, r *http.Request) {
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
func (p *sandboxProxy) LLMOpenAI(w http.ResponseWriter, r *http.Request) {
	p.forwardLLM(w, r, "https://api.openai.com", p.Cfg.OpenAIKey,
		sandboxProxyPrefix+"openai", "llm:proxy", openaiEndpoints,
		func(req *http.Request) {
			req.Header.Set("Authorization", "Bearer "+p.Cfg.OpenAIKey)
		})
}

// ---- internals ----

func (p *sandboxProxy) forwardLLM(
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
		failProxyDisabled.Answer(w, r, nil)
		return
	}
	if _, ok := p.requireClaims(w, r, scope); !ok {
		return
	}
	tail := strings.TrimPrefix(r.URL.Path, trim)
	if !allowedLLMEndpoint(allowed, r.Method, tail) {
		failProxyEndpoint.Answer(w, r, nil)
		return
	}
	if key == "" {
		failProxyNoKey.Answer(w, r, nil)
		return
	}
	target, err := url.Parse(upstream + tail)
	if err != nil {
		failure.Internal.Answer(w, r, err)
		return
	}
	target.RawQuery = r.URL.RawQuery

	req, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), r.Body)
	if err != nil {
		failure.Internal.Answer(w, r, err)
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
		failProxyUpstream.Answer(w, r, err)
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
func (p *sandboxProxy) requireClaims(w http.ResponseWriter, r *http.Request, scope string) (*jwt.Claims, bool) {
	if p.Validator == nil {
		failProxyUnchecked.Answer(w, r, nil)
		return nil, false
	}
	tok, ok := auth.BearerToken(r.Header.Get("Authorization"))
	if !ok {
		failProxyToken.Answer(w, r, errors.New("no bearer token"))
		return nil, false
	}
	claims, err := p.Validator.Validate(tok)
	if err != nil {
		failProxyToken.Answer(w, r, err)
		return nil, false
	}
	if !slices.Contains(claims.Aud, "wallfacer-sandbox-proxy") {
		failProxyScope.Answer(w, r, errors.New("the audience is another"))
		return nil, false
	}
	if !slices.Contains(proxyScopes(tok), scope) {
		failProxyScope.Answer(w, r, fmt.Errorf("the scope %s is missing", scope))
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
