// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/reply"
)

// privateIPNets lists networks blocked for SSRF prevention: RFC 1918 private
// ranges, loopback (IPv4 and IPv6), and link-local ranges. Populated once at
// init to avoid repeated CIDR parsing on every validateBaseURL call.
var privateIPNets []*net.IPNet

func init() {
	for _, cidr := range []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"127.0.0.0/8",
		"::1/128",
		"169.254.0.0/16",
		"fe80::/10",
	} {
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			panic("invalid CIDR in privateIPNets: " + cidr)
		}
		privateIPNets = append(privateIPNets, network)
	}
}

// isPrivateIP reports whether ip falls in a private, loopback, or link-local
// address range.
func isPrivateIP(ip net.IP) bool {
	for _, network := range privateIPNets {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// validateBaseURL validates that u is safe to use as a remote API base URL.
// It rejects: non-https schemes, bare IP addresses, single-label hostnames
// (e.g. "localhost"), and hostnames that resolve to private/loopback/link-local
// IP addresses.
func validateBaseURL(ctx context.Context, u string) error {
	parsed, err := url.Parse(u)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if parsed.Scheme != "https" {
		return fmt.Errorf("URL scheme must be https, got %q", parsed.Scheme)
	}
	hostname := parsed.Hostname()
	if hostname == "" {
		return fmt.Errorf("URL must have a non-empty hostname")
	}
	// Reject bare IP addresses (IPv4 and IPv6).
	if ip := net.ParseIP(hostname); ip != nil {
		return fmt.Errorf("bare IP addresses are not allowed as the base URL hostname")
	}
	// Require at least one dot to rule out single-label names like "localhost"
	// or the names of a local network, which may resolve to private addresses.
	if !strings.Contains(hostname, ".") {
		return fmt.Errorf("hostname %q must be a fully qualified domain name (must contain at least one dot)", hostname)
	}
	// Resolve to IPs and verify none fall in a blocked range.
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(lookupCtx, hostname)
	if err != nil {
		return fmt.Errorf("cannot resolve hostname %q: %w", hostname, err)
	}
	for _, addr := range addrs {
		if isPrivateIP(addr.IP) {
			return fmt.Errorf("hostname %q resolves to a restricted IP address (%s)", hostname, addr.IP)
		}
	}
	return nil
}

// settingsURL checks the address of a provider that a request sets, if any. It
// answers the request when it returns false.
func settingsURL(w http.ResponseWriter, r *http.Request, field string, address *string) bool {
	if value(address) == "" {
		return true
	}
	if err := validateBaseURL(r.Context(), *address); err != nil {
		failWith(w, r, failSettingsURL, err, map[string]any{"field": field})
		return false
	}
	return true
}

// envConfigResponse is the JSON representation of the env config sent to the UI.
// Sensitive tokens are masked so they are never exposed in full over HTTP.
//
//ts:export EnvConfig
type envConfigResponse struct {
	SecretStore          string            `json:"secret_store"`
	OAuthToken           string            `json:"oauth_token"` // masked
	APIKey               string            `json:"api_key"`     // masked
	BaseURL              string            `json:"base_url"`
	OpenAIAPIKey         string            `json:"openai_api_key"` // masked
	OpenAIBaseURL        string            `json:"openai_base_url"`
	CursorAPIKey         string            `json:"cursor_api_key"` // masked
	Model                string            `json:"model"`          // for work, as [harness.AccountOf] reads it; empty: the first account that is ready
	TestModel            string            `json:"test_model"`     // for tests; empty: what the task runs on
	SmallModel           string            `json:"small_model"`    // for titles, summaries and commit messages; empty: see ServerSettings
	MaxParallelTasks     int               `json:"max_parallel_tasks"`
	MaxTestParallelTasks int               `json:"max_test_parallel_tasks"`
	MaxAgents            int               `json:"max_agents"`
	AgentNice            int               `json:"agent_nice"`
	ReviewForks          int               `json:"review_forks"`
	ReviewRounds         int               `json:"review_rounds"`
	ReviewCostCap        int               `json:"review_cost_cap"`
	OversightInterval    int               `json:"oversight_interval"`
	KeepAwake            bool              `json:"keep_awake"`        // whether the computer is kept awake now
	LookForUpdates       bool              `json:"look_for_updates"`  // whether wallfacer looks for a newer release of itself
	NotifyWaiting        bool              `json:"notify_waiting"`    // tells the person when a task waits for them
	NotifyFailing        bool              `json:"notify_failing"`    // and when a branch fails
	NotifyProduction     bool              `json:"notify_production"` // and when something is wrong in production
	NotifyDay            envconfig.Morning `json:"notify_day"`        // and of their day, at this time
	ShowsNotices         bool              `json:"shows_notices"`     // whether the computer shows what no browser does
}

// GetEnvConfig returns the current env configuration with tokens masked.
func (h *Handler) GetEnvConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := envconfig.Parse(h.envFile)
	if err != nil {
		fail(w, r, failSettingsNotRead, err)
		return
	}
	maxParallel := cfg.MaxParallelTasks
	if maxParallel <= 0 {
		maxParallel = constants.DefaultMaxConcurrentTasks
	}
	maxTestParallel := cfg.MaxTestParallelTasks
	if maxTestParallel <= 0 {
		maxTestParallel = constants.DefaultMaxTestConcurrentTasks
	}
	// Review depth: report the effective value (env override, else the minimum
	// floor defaults). agentNice 0 reports the backend default; negative means
	// throttling is disabled. maxAgents 0 means unlimited.
	reviewForks := cfg.ReviewForkCount
	if reviewForks <= 0 {
		reviewForks = reviewForkCount
	}
	reviewRounds := cfg.ReviewMaxRounds
	if reviewRounds <= 0 {
		reviewRounds = reviewMaxRounds
	}
	reviewCap := cfg.ReviewCostCap
	if reviewCap <= 0 {
		reviewCap = reviewCostCap
	}
	agentNice := cfg.AgentNice
	if agentNice == 0 {
		agentNice = executor.DefaultAgentNice
	}
	reply.JSON(w, http.StatusOK, envConfigResponse{
		SecretStore: cfg.SecretStore, OAuthToken: envconfig.MaskToken(cfg.OAuthToken),
		APIKey:               envconfig.MaskToken(cfg.APIKey),
		BaseURL:              cfg.BaseURL,
		OpenAIAPIKey:         envconfig.MaskToken(cfg.OpenAIAPIKey),
		OpenAIBaseURL:        cfg.OpenAIBaseURL,
		CursorAPIKey:         envconfig.MaskToken(cfg.CursorAPIKey),
		Model:                cfg.Model,
		TestModel:            cfg.TestModel,
		SmallModel:           cfg.SmallModel,
		MaxParallelTasks:     maxParallel,
		MaxTestParallelTasks: maxTestParallel,
		MaxAgents:            cfg.MaxAgents,
		AgentNice:            agentNice,
		ReviewForks:          reviewForks,
		ReviewRounds:         reviewRounds,
		ReviewCostCap:        reviewCap,
		OversightInterval:    cfg.OversightInterval,
		KeepAwake:            h.host.Awake(),
		LookForUpdates:       cfg.LookForUpdates,
		NotifyWaiting:        cfg.NotifyWaiting,
		NotifyFailing:        cfg.NotifyFailing,
		NotifyProduction:     cfg.NotifyProduction,
		NotifyDay:            cfg.NotifyDay,
		ShowsNotices:         h.host.ShowsNotices(),
	})
}

// UpdateEnvConfig writes changes to the env file.
//
// Pointer semantics per field:
//   - field absent from JSON body (null) → leave unchanged
//   - field present with a value          → update
//   - field present with ""               → clear (for non-secret fields)
//
// For a secret, an empty value is "no change", since its field is empty while it is set. It is
// removed by its name in "remove".
func (h *Handler) UpdateEnvConfig(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		SecretStore          *string            `json:"secret_store"`
		OAuthToken           *string            `json:"oauth_token"`
		APIKey               *string            `json:"api_key"`
		BaseURL              *string            `json:"base_url"`
		OpenAIAPIKey         *string            `json:"openai_api_key"`
		OpenAIBaseURL        *string            `json:"openai_base_url"`
		CursorAPIKey         *string            `json:"cursor_api_key"`
		Model                *string            `json:"model"`
		TestModel            *string            `json:"test_model"`
		SmallModel           *string            `json:"small_model"`
		MaxParallelTasks     *float64           `json:"max_parallel_tasks"`
		MaxTestParallelTasks *float64           `json:"max_test_parallel_tasks"`
		MaxAgents            *float64           `json:"max_agents"`
		AgentNice            *float64           `json:"agent_nice"`
		ReviewForks          *float64           `json:"review_forks"`
		ReviewRounds         *float64           `json:"review_rounds"`
		ReviewCostCap        *float64           `json:"review_cost_cap"`
		OversightInterval    *float64           `json:"oversight_interval"`
		TerminalEnabled      *bool              `json:"terminal_enabled"`
		KeepAwake            *bool              `json:"keep_awake"`
		LookForUpdates       *bool              `json:"look_for_updates"`
		NotifyWaiting        *bool              `json:"notify_waiting"`
		NotifyFailing        *bool              `json:"notify_failing"`
		NotifyProduction     *bool              `json:"notify_production"`
		NotifyDay            *envconfig.Morning `json:"notify_day"`
		Remove               []string           `json:"remove"`
	}](w, r)
	if !ok {
		return
	}

	updates := envconfig.Updates{
		SecretStore: req.SecretStore, OAuthToken: unlessEmpty(req.OAuthToken),
		APIKey:           unlessEmpty(req.APIKey),
		BaseURL:          req.BaseURL,
		OpenAIAPIKey:     unlessEmpty(req.OpenAIAPIKey),
		OpenAIBaseURL:    req.OpenAIBaseURL,
		CursorAPIKey:     unlessEmpty(req.CursorAPIKey),
		Model:            trimmed(req.Model),
		TestModel:        trimmed(req.TestModel),
		SmallModel:       trimmed(req.SmallModel),
		TerminalEnabled:  envBool(req.TerminalEnabled),
		KeepAwake:        envBool(req.KeepAwake),
		LookForUpdates:   envBool(req.LookForUpdates),
		NotifyWaiting:    envBool(req.NotifyWaiting),
		NotifyFailing:    envBool(req.NotifyFailing),
		NotifyProduction: envBool(req.NotifyProduction),
	}
	for _, name := range req.Remove {
		secret, known := map[string]**string{
			"oauth_token": &updates.OAuthToken, "api_key": &updates.APIKey,
			"openai_api_key": &updates.OpenAIAPIKey, "cursor_api_key": &updates.CursorAPIKey,
		}[name]
		if !known {
			fail(w, r, failSettingsRemove, nil)
			return
		}
		*secret = new("")
	}
	for _, n := range []envNumber{
		{"max_parallel_tasks", req.MaxParallelTasks, 1, noMaximum, &updates.MaxParallel},
		{"max_test_parallel_tasks", req.MaxTestParallelTasks, 1, noMaximum, &updates.MaxTestParallel},
		{"max_agents", req.MaxAgents, 0, noMaximum, &updates.MaxAgents}, // 0 means no limit
		// -1 leaves the priority of agents alone, 0 means the default one.
		{"agent_nice", req.AgentNice, -1, 19, &updates.AgentNice},
		{"review_forks", req.ReviewForks, 1, noMaximum, &updates.ReviewForks},
		{"review_rounds", req.ReviewRounds, 1, noMaximum, &updates.ReviewRounds},
		{"review_cost_cap", req.ReviewCostCap, 1, noMaximum, &updates.ReviewCostCap},
		{"oversight_interval", req.OversightInterval, 0, 120, &updates.OversightInterval}, // minutes; 0 turns it off
	} {
		if !n.store() {
			failWith(w, r, failSettingsNumber, nil, n.limits())
			return
		}
	}

	if !settingsURL(w, r, "base_url", req.BaseURL) || !settingsURL(w, r, "openai_base_url", req.OpenAIBaseURL) {
		return
	}

	if req.SecretStore != nil && *req.SecretStore != "file" && *req.SecretStore != "keyring" {
		fail(w, r, failSettingsSecretStore, nil)
		return
	}

	if day := req.NotifyDay; day != nil {
		if err := day.Validate(); err != nil {
			fail(w, r, failSettingsDay, err)
			return
		}
		updates.NotifyDay = new(day.String())
	}

	if req.KeepAwake != nil {
		if err := h.host.KeepAwake(*req.KeepAwake); err != nil {
			fail(w, r, failSettingsAwake, err)
			return
		}
	}

	if err := envconfig.Update(h.envFile, updates); err != nil {
		fail(w, r, failSettingsNotSaved, err)
		return
	}
	if req.LookForUpdates != nil {
		h.host.LookForUpdates(*req.LookForUpdates)
	}

	// Invalidate the cached parallel-limit values so the next call to
	// maxConcurrentTasks / maxTestConcurrentTasks re-reads from the env file.
	h.cachedMaxParallel.Invalidate()
	h.cachedMaxTestParallel.Invalidate()
	h.wishes.Invalidate()
	h.boards.settings.Publish(struct{}{}) // which has the limit

	// More tasks may run now, in every workspace that has no limit of its own.
	h.eachBoard(func(b *Board) {
		if req.MaxParallelTasks != nil {
			b.startPasses(b.tryAutoPromote) //nolint:contextcheck // the pass outlives the request
		}
		if req.MaxTestParallelTasks != nil {
			b.startPasses(b.tryAutoTest) //nolint:contextcheck // the pass outlives the request
		}
		b.startListening(value(req.NotifyWaiting), value(req.NotifyFailing)) //nolint:contextcheck // the pass outlives the request
	})

	w.WriteHeader(http.StatusNoContent)
}

var (
	failSettingsNumber = newFailure(http.StatusUnprocessableEntity, "settings_number_out_of_range",
		"A number is outside the range of its setting. Enter a whole number within the range.")
	failSettingsRemove = newFailure(http.StatusUnprocessableEntity, "settings_remove_unknown",
		"Only a saved token or key can be removed.")
	failSettingsURL = newFailure(http.StatusUnprocessableEntity, "settings_url_invalid",
		"This address cannot be used. Enter the full address of a public server, starting with https://.")
	failSettingsSecretStore = newFailure(http.StatusUnprocessableEntity, "settings_secret_store_unknown",
		"Keys are kept in the settings file or in the keychain of your system. Choose one of the two.")
	failSettingsDay = newFailure(http.StatusUnprocessableEntity, "settings_day_invalid",
		"This is not a time of day. Enter one like 08:30.")
	failSettingsAwake = newFailure(http.StatusServiceUnavailable, "settings_awake",
		"This computer cannot be kept awake by Wallfacer. Change when it goes to sleep in the settings of the system.")
	failSettingsNotRead = newFailure(http.StatusInternalServerError, "settings_not_read",
		"The settings could not be read. Check that the file can be read and, if your keys are in the keychain of your system, that it is unlocked.")
	failSettingsNotSaved = newFailure(http.StatusInternalServerError, "settings_not_saved",
		"The settings could not be saved. Check that the settings file can be written, then try again.")
)

// noMaximum is the upper limit of a number that has none of its own. It keeps
// what is stored within the integers of every platform.
const noMaximum = math.MaxInt32

// envNumber is a number of a settings request and the range it has to be in.
type envNumber struct {
	field    string
	value    *float64
	min, max int
	into     **string
}

// store hands the number over to be written, and reports false when the setting
// cannot hold it. An absent number leaves the setting alone.
func (n envNumber) store() bool {
	if n.value == nil {
		return true
	}
	v := *n.value
	if v != math.Trunc(v) || v < float64(n.min) || v > float64(n.max) {
		return false
	}
	s := strconv.Itoa(int(v))
	*n.into = &s
	return true
}

func (n envNumber) limits() map[string]any {
	limits := map[string]any{"field": n.field, "min": n.min}
	if n.max != noMaximum {
		limits["max"] = n.max
	}
	return limits
}

func trimmed(s *string) *string {
	if s == nil {
		return nil
	}
	return new(strings.TrimSpace(*s))
}

func envBool(v *bool) *string {
	if v == nil {
		return nil
	}
	s := strconv.FormatBool(*v)
	return &s
}
