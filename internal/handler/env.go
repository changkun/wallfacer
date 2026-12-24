// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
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
	// or internal container names that may resolve to private addresses.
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

// envConfigResponse is the JSON representation of the env config sent to the UI.
// Sensitive tokens are masked so they are never exposed in full over HTTP.
type envConfigResponse struct {
	SecretStore          string                               `json:"secret_store"`
	OAuthToken           string                               `json:"oauth_token"` // masked
	APIKey               string                               `json:"api_key"`     // masked
	BaseURL              string                               `json:"base_url"`
	OpenAIAPIKey         string                               `json:"openai_api_key"` // masked
	OpenAIBaseURL        string                               `json:"openai_base_url"`
	CursorAPIKey         string                               `json:"cursor_api_key"` // masked
	DefaultModel         string                               `json:"default_model"`
	TitleModel           string                               `json:"title_model"`
	CodexDefaultModel    string                               `json:"codex_default_model"`
	CodexTitleModel      string                               `json:"codex_title_model"`
	DefaultSandbox       harness.ID                           `json:"default_sandbox"`
	SandboxByActivity    map[store.SandboxActivity]harness.ID `json:"sandbox_by_activity,omitempty"`
	MaxParallelTasks     int                                  `json:"max_parallel_tasks"`
	MaxTestParallelTasks int                                  `json:"max_test_parallel_tasks"`
	MaxAgents            int                                  `json:"max_agents"`
	AgentNice            int                                  `json:"agent_nice"`
	ReviewForks          int                                  `json:"review_forks"`
	ReviewRounds         int                                  `json:"review_rounds"`
	ReviewCostCap        int                                  `json:"review_cost_cap"`
	OversightInterval    int                                  `json:"oversight_interval"`
	ArchivedTasksPerPage int                                  `json:"archived_tasks_per_page"`
	AutoPushEnabled      bool                                 `json:"auto_push_enabled"`
	AutoPushThreshold    int                                  `json:"auto_push_threshold"`
}

// sandboxTestResponse is the JSON body returned after running a sandbox
// smoke-check via POST /api/env/test.
type sandboxTestResponse struct {
	TaskID          string     `json:"task_id"`
	Sandbox         harness.ID `json:"sandbox"`
	Status          string     `json:"status"`
	LastTestResult  string     `json:"last_test_result,omitempty"`
	Result          string     `json:"result,omitempty"`
	StopReason      string     `json:"stop_reason,omitempty"`
	ReauthAvailable bool       `json:"reauth_available,omitzero"`
}

// sandboxTestRequest is the JSON body accepted by POST /api/env/test.
// All credential fields use pointer semantics: nil means "use saved value".
type sandboxTestRequest struct {
	Sandbox           *harness.ID                          `json:"sandbox"`
	Timeout           *int                                 `json:"timeout"`
	Prompt            *string                              `json:"prompt"`
	OAuthToken        *string                              `json:"oauth_token"`
	APIKey            *string                              `json:"api_key"`
	BaseURL           *string                              `json:"base_url"`
	OpenAIAPIKey      *string                              `json:"openai_api_key"`
	OpenAIBaseURL     *string                              `json:"openai_base_url"`
	CursorAPIKey      *string                              `json:"cursor_api_key"`
	DefaultModel      *string                              `json:"default_model"`
	TitleModel        *string                              `json:"title_model"`
	CodexDefaultModel *string                              `json:"codex_default_model"`
	CodexTitleModel   *string                              `json:"codex_title_model"`
	DefaultSandbox    *harness.ID                          `json:"default_sandbox"`
	SandboxByActivity map[store.SandboxActivity]harness.ID `json:"sandbox_by_activity"`
}

// GetEnvConfig returns the current env configuration with tokens masked.
func (h *Handler) GetEnvConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := envconfig.Parse(h.envFile)
	if err != nil {
		http.Error(w, "failed to read env file: "+err.Error(), http.StatusInternalServerError)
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
	autoPushThreshold := cfg.AutoPushThreshold
	if autoPushThreshold <= 0 {
		autoPushThreshold = 1
	}
	archivedTasksPerPage := cfg.ArchivedTasksPerPage
	if archivedTasksPerPage <= 0 {
		archivedTasksPerPage = constants.DefaultArchivedTasksPerPage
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
	httpjson.Write(w, http.StatusOK, envConfigResponse{
		SecretStore: cfg.SecretStore, OAuthToken: envconfig.MaskToken(cfg.OAuthToken),
		APIKey:               envconfig.MaskToken(cfg.APIKey),
		BaseURL:              cfg.BaseURL,
		OpenAIAPIKey:         envconfig.MaskToken(cfg.OpenAIAPIKey),
		OpenAIBaseURL:        cfg.OpenAIBaseURL,
		CursorAPIKey:         envconfig.MaskToken(cfg.CursorAPIKey),
		DefaultModel:         cfg.DefaultModel,
		TitleModel:           cfg.TitleModel,
		CodexDefaultModel:    cfg.CodexDefaultModel,
		CodexTitleModel:      cfg.CodexTitleModel,
		DefaultSandbox:       cfg.DefaultSandbox,
		SandboxByActivity:    cfg.SandboxByActivity(),
		MaxParallelTasks:     maxParallel,
		MaxTestParallelTasks: maxTestParallel,
		MaxAgents:            cfg.MaxAgents,
		AgentNice:            agentNice,
		ReviewForks:          reviewForks,
		ReviewRounds:         reviewRounds,
		ReviewCostCap:        reviewCap,
		OversightInterval:    cfg.OversightInterval,
		ArchivedTasksPerPage: archivedTasksPerPage,
		AutoPushEnabled:      cfg.AutoPushEnabled,
		AutoPushThreshold:    autoPushThreshold,
	})
}

// TestSandbox spins up a sandbox with the provided (or saved) credentials and
// model settings and runs a smoke-check prompt.
//
// This is used by the settings modal "Test" button for each sandbox block.
func (h *Handler) TestSandbox(w http.ResponseWriter, r *http.Request) {
	req, ok := httpjson.DecodeBody[sandboxTestRequest](w, r)
	if !ok {
		return
	}

	sb := harness.Claude
	if req.Sandbox != nil {
		if !req.Sandbox.IsValid() {
			http.Error(w, "invalid sandbox: unknown harness", http.StatusBadRequest)
			return
		}
		sb = *req.Sandbox
	}

	// Preserve existing token handling behavior (empty string means no change).
	if req.OAuthToken != nil && *req.OAuthToken == "" {
		req.OAuthToken = nil
	}
	if req.APIKey != nil && *req.APIKey == "" {
		req.APIKey = nil
	}
	if req.OpenAIAPIKey != nil && *req.OpenAIAPIKey == "" {
		req.OpenAIAPIKey = nil
	}
	if req.CursorAPIKey != nil && *req.CursorAPIKey == "" {
		req.CursorAPIKey = nil
	}

	// Validate base URLs (same checks as regular env updates).
	if req.BaseURL != nil && *req.BaseURL != "" {
		if err := validateBaseURL(r.Context(), *req.BaseURL); err != nil {
			http.Error(w, "invalid base_url: "+err.Error(), http.StatusUnprocessableEntity)
			return
		}
	}
	if req.OpenAIBaseURL != nil && *req.OpenAIBaseURL != "" {
		if err := validateBaseURL(r.Context(), *req.OpenAIBaseURL); err != nil {
			http.Error(w, "invalid openai_base_url: "+err.Error(), http.StatusUnprocessableEntity)
			return
		}
	}

	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}

	tempEnvFile, err := h.buildTestEnvFile(req)
	if err != nil {
		http.Error(w, "failed to prepare test env: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer envconfig.RemoveTestFile(tempEnvFile)

	timeout := 3
	if req.Timeout != nil {
		timeout = *req.Timeout
	}

	prompt := "You are a smoke-check for sandbox connectivity and auth. Reply with PASS."
	if req.Prompt != nil && strings.TrimSpace(*req.Prompt) != "" {
		prompt = strings.TrimSpace(*req.Prompt)
	}

	task, err := s.CreateTaskWithOptions(r.Context(), store.TaskCreateOptions{
		Prompt:  prompt,
		Timeout: timeout,
		Sandbox: sb,
		Tags:    []string{"sandbox-test"},
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.UpdateTaskStatus(r.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.UpdateTaskTestRun(r.Context(), task.ID, true, ""); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	probeRunner := runner.NewRunner(s, runner.RunnerConfig{
		Command:       h.runner.Command(),
		EnvFile:       tempEnvFile,
		Workspaces:    h.currentWorkspaces(),
		WorktreesDir:  h.runner.WorktreesDir(),
		TmpDir:        h.runner.TmpDir(),
		CodexAuthPath: h.runner.CodexAuthPath(),
	})
	//nolint:contextcheck // a run lives under its runner's own context; the task's timeout bounds the probe
	probeRunner.Run(task.ID, prompt, "", false)

	updated, err := s.GetTask(r.Context(), task.ID)
	if err != nil {
		http.Error(w, "failed to read sandbox test result: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Keep test tasks visible for auditability and quick re-test.
	// In the happy path a sandbox connectivity test that returns a PASS
	// is represented as a terminal done task; failures keep their natural
	// terminal state from the runner.
	if updated.Status == store.TaskStatusWaiting && updated.LastTestResult == "pass" {
		if err := s.ForceUpdateTaskStatus(r.Context(), task.ID, store.TaskStatusDone); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		updated.Status = store.TaskStatusDone
		updated, err = s.GetTask(r.Context(), task.ID)
		if err != nil {
			http.Error(w, "failed to read sandbox test result: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	// Auto-archive smoke-test tasks so they don't clutter the board.
	if archiveErr := s.SetTaskArchived(r.Context(), task.ID, true); archiveErr != nil {
		logger.Handler.Warn("sandbox test: failed to archive smoke task", "task", task.ID, "error", archiveErr)
		// non-fatal: the test result is still returned correctly
	}

	resp := sandboxTestResponse{
		TaskID:         updated.ID.String(),
		Sandbox:        sb,
		Status:         string(updated.Status),
		LastTestResult: updated.LastTestResult,
	}
	if updated.Result != nil {
		resp.Result = *updated.Result
	}
	if updated.StopReason != nil {
		resp.StopReason = *updated.StopReason
	}

	passed := strings.EqualFold(updated.LastTestResult, "pass") &&
		(updated.Status == store.TaskStatusDone || updated.Status == store.TaskStatusWaiting)
	h.setSandboxTestPassed(sb, passed)

	// Detect auth errors and offer re-auth when OAuth is available.
	if !passed {
		resp.ReauthAvailable = isAuthError(resp.Result, resp.LastTestResult) &&
			isOAuthAvailable(sb, h.envFile)
	}

	httpjson.Write(w, http.StatusOK, resp)
}

// buildTestEnvFile creates a temporary .env file by copying the current env
// file and applying any overrides from the sandbox test request. The caller
// is responsible for removing the temp file after use.
func (h *Handler) buildTestEnvFile(req *sandboxTestRequest) (string, error) {
	tempFile, err := os.CreateTemp("", "wallfacer-env-test-")
	if err != nil {
		return "", err
	}
	_ = tempFile.Close()
	success := false
	defer func() {
		if !success {
			envconfig.RemoveTestFile(tempFile.Name())
		}
	}()
	if h.envFile != "" {
		if err := envconfig.CloneForTest(h.envFile, tempFile.Name()); err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}

	if err := envconfig.Update(tempFile.Name(), envconfig.Updates{
		OAuthToken:        req.OAuthToken,
		APIKey:            req.APIKey,
		BaseURL:           req.BaseURL,
		OpenAIAPIKey:      req.OpenAIAPIKey,
		OpenAIBaseURL:     req.OpenAIBaseURL,
		CursorAPIKey:      req.CursorAPIKey,
		DefaultModel:      req.DefaultModel,
		TitleModel:        req.TitleModel,
		CodexDefaultModel: req.CodexDefaultModel,
		CodexTitleModel:   req.CodexTitleModel,
	}); err != nil {
		return "", err
	}
	if err := envconfig.UpdateSandboxSettings(
		tempFile.Name(),
		req.DefaultSandbox,
		req.SandboxByActivity,
	); err != nil {
		return "", err
	}

	success = true
	return tempFile.Name(), nil
}

// UpdateEnvConfig writes changes to the env file.
//
// Pointer semantics per field:
//   - field absent from JSON body (null) → leave unchanged
//   - field present with a value          → update
//   - field present with ""               → clear (for non-secret fields)
//
// For token fields (oauth_token, api_key, openai_api_key), an empty value is treated
// as "no change" to prevent accidental token deletion.
func (h *Handler) UpdateEnvConfig(w http.ResponseWriter, r *http.Request) {
	req, ok := httpjson.DecodeBody[struct {
		SecretStore          *string                              `json:"secret_store"`
		OAuthToken           *string                              `json:"oauth_token"`
		APIKey               *string                              `json:"api_key"`
		BaseURL              *string                              `json:"base_url"`
		OpenAIAPIKey         *string                              `json:"openai_api_key"`
		OpenAIBaseURL        *string                              `json:"openai_base_url"`
		CursorAPIKey         *string                              `json:"cursor_api_key"`
		DefaultModel         *string                              `json:"default_model"`
		TitleModel           *string                              `json:"title_model"`
		CodexDefaultModel    *string                              `json:"codex_default_model"`
		CodexTitleModel      *string                              `json:"codex_title_model"`
		DefaultSandbox       *harness.ID                          `json:"default_sandbox"`
		SandboxByActivity    map[store.SandboxActivity]harness.ID `json:"sandbox_by_activity"`
		MaxParallelTasks     *int                                 `json:"max_parallel_tasks"`
		MaxTestParallelTasks *int                                 `json:"max_test_parallel_tasks"`
		MaxAgents            *int                                 `json:"max_agents"`
		AgentNice            *int                                 `json:"agent_nice"`
		ReviewForks          *int                                 `json:"review_forks"`
		ReviewRounds         *int                                 `json:"review_rounds"`
		ReviewCostCap        *int                                 `json:"review_cost_cap"`
		OversightInterval    *int                                 `json:"oversight_interval"`
		ArchivedTasksPerPage *int                                 `json:"archived_tasks_per_page"`
		AutoPushEnabled      *bool                                `json:"auto_push_enabled"`
		AutoPushThreshold    *int                                 `json:"auto_push_threshold"`
		TerminalEnabled      *bool                                `json:"terminal_enabled"`
	}](w, r)
	if !ok {
		return
	}

	// Guard: treat empty-string tokens and secrets as "no change" to avoid accidental clears.
	if req.OAuthToken != nil && *req.OAuthToken == "" {
		req.OAuthToken = nil
	}
	if req.APIKey != nil && *req.APIKey == "" {
		req.APIKey = nil
	}
	if req.OpenAIAPIKey != nil && *req.OpenAIAPIKey == "" {
		req.OpenAIAPIKey = nil
	}
	if req.CursorAPIKey != nil && *req.CursorAPIKey == "" {
		req.CursorAPIKey = nil
	}
	// Convert max_parallel_tasks int to string for the env file.
	var maxParallel *string
	if req.MaxParallelTasks != nil {
		v := max(*req.MaxParallelTasks, 1)
		s := fmt.Sprintf("%d", v)
		maxParallel = &s
	}

	// Convert max_test_parallel_tasks int to string for the env file.
	var maxTestParallel *string
	if req.MaxTestParallelTasks != nil {
		v := max(*req.MaxTestParallelTasks, 1)
		s := fmt.Sprintf("%d", v)
		maxTestParallel = &s
	}

	// Convert max_agents int to string. Clamp to [0, ∞): 0 = unlimited.
	var maxAgents *string
	if req.MaxAgents != nil {
		v := max(*req.MaxAgents, 0)
		s := fmt.Sprintf("%d", v)
		maxAgents = &s
	}

	// Convert agent_nice int to string. Clamp to [-1, 19]: -1 disables
	// throttling, 0 keeps the backend default, 1..19 sets the niceness.
	var agentNice *string
	if req.AgentNice != nil {
		v := min(max(*req.AgentNice, -1), 19)
		s := fmt.Sprintf("%d", v)
		agentNice = &s
	}

	// Convert review forks/rounds/cost-cap. Forks/rounds clamp to [1, ∞);
	// cost cap to [1, ∞). These apply live (reviewTuning re-reads on each run).
	var reviewForks *string
	if req.ReviewForks != nil {
		v := max(*req.ReviewForks, 1)
		s := fmt.Sprintf("%d", v)
		reviewForks = &s
	}
	var reviewRounds *string
	if req.ReviewRounds != nil {
		v := max(*req.ReviewRounds, 1)
		s := fmt.Sprintf("%d", v)
		reviewRounds = &s
	}
	var reviewCostCap *string
	if req.ReviewCostCap != nil {
		v := max(*req.ReviewCostCap, 1)
		s := fmt.Sprintf("%d", v)
		reviewCostCap = &s
	}

	// Convert oversight_interval int to string for the env file.
	// Clamp to [0, 120]: 0 = disabled; 120 minutes = max.
	var oversightInterval *string
	if req.OversightInterval != nil {
		v := min(max(*req.OversightInterval, 0), 120)
		s := fmt.Sprintf("%d", v)
		oversightInterval = &s
	}
	var archivedTasksPerPage *string
	if req.ArchivedTasksPerPage != nil {
		v := min(max(*req.ArchivedTasksPerPage, 1), 200)
		s := fmt.Sprintf("%d", v)
		archivedTasksPerPage = &s
	}

	// Convert auto_push_enabled bool to string for the env file.
	var autoPush *string
	if req.AutoPushEnabled != nil {
		v := "false"
		if *req.AutoPushEnabled {
			v = "true"
		}
		autoPush = &v
	}

	// Convert auto_push_threshold int to string for the env file.
	// Clamp to [1, ∞): minimum threshold is 1 commit ahead.
	var autoPushThreshold *string
	if req.AutoPushThreshold != nil {
		v := max(*req.AutoPushThreshold, 1)
		s := fmt.Sprintf("%d", v)
		autoPushThreshold = &s
	}

	var terminalEnabled *string
	if req.TerminalEnabled != nil {
		v := "false"
		if *req.TerminalEnabled {
			v = "true"
		}
		terminalEnabled = &v
	}

	// Validate the base URL if provided to prevent SSRF.
	if req.BaseURL != nil && *req.BaseURL != "" {
		if err := validateBaseURL(r.Context(), *req.BaseURL); err != nil {
			http.Error(w, "invalid base_url: "+err.Error(), http.StatusUnprocessableEntity)
			return
		}
	}
	if req.OpenAIBaseURL != nil && *req.OpenAIBaseURL != "" {
		if err := validateBaseURL(r.Context(), *req.OpenAIBaseURL); err != nil {
			http.Error(w, "invalid openai_base_url: "+err.Error(), http.StatusUnprocessableEntity)
			return
		}
	}

	if req.SecretStore != nil && *req.SecretStore != "file" && *req.SecretStore != "keyring" {
		http.Error(w, "secret_store must be file or keyring", http.StatusUnprocessableEntity)
		return
	}

	if err := envconfig.Update(h.envFile, envconfig.Updates{
		SecretStore: req.SecretStore, OAuthToken: req.OAuthToken,
		APIKey:               req.APIKey,
		BaseURL:              req.BaseURL,
		OpenAIAPIKey:         req.OpenAIAPIKey,
		OpenAIBaseURL:        req.OpenAIBaseURL,
		CursorAPIKey:         req.CursorAPIKey,
		DefaultModel:         req.DefaultModel,
		TitleModel:           req.TitleModel,
		CodexDefaultModel:    req.CodexDefaultModel,
		CodexTitleModel:      req.CodexTitleModel,
		MaxParallel:          maxParallel,
		MaxTestParallel:      maxTestParallel,
		MaxAgents:            maxAgents,
		AgentNice:            agentNice,
		ReviewForks:          reviewForks,
		ReviewRounds:         reviewRounds,
		ReviewCostCap:        reviewCostCap,
		OversightInterval:    oversightInterval,
		ArchivedTasksPerPage: archivedTasksPerPage,
		AutoPush:             autoPush,
		AutoPushThreshold:    autoPushThreshold,
		TerminalEnabled:      terminalEnabled,
	}); err != nil {
		http.Error(w, "failed to update env file: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Any env update may affect sandbox connectivity/model settings; require
	// a fresh sandbox test before allowing API-key codex tasks again.
	// If valid host codex auth is present, keep codex usable.
	h.setSandboxTestPassed(harness.Codex, false)
	h.refreshCodexBootstrapAuthState()
	if err := envconfig.UpdateSandboxSettings(
		h.envFile,
		req.DefaultSandbox,
		req.SandboxByActivity,
	); err != nil {
		http.Error(w, "failed to update env file: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Invalidate the cached parallel-limit values so the next call to
	// maxConcurrentTasks / maxTestConcurrentTasks re-reads from the env file.
	h.cachedMaxParallel.Invalidate()
	h.cachedMaxTestParallel.Invalidate()

	// When the parallel task limit changes, re-evaluate immediately so new
	// capacity is filled without waiting for the next store event.
	if req.MaxParallelTasks != nil {
		//nolint:contextcheck // the pass outlives the request and stops with the server
		h.goBackground("auto-promote", func() { h.tryAutoPromote(h.runner.ShutdownCtx()) })
	}
	if req.MaxTestParallelTasks != nil {
		//nolint:contextcheck // the pass outlives the request and stops with the server
		h.goBackground("auto-test", func() { h.tryAutoTest(h.runner.ShutdownCtx()) })
	}

	w.WriteHeader(http.StatusNoContent)
}

// isAuthError checks if the test output contains authentication error indicators.
func isAuthError(result, lastTestResult string) bool {
	combined := strings.ToLower(result + " " + lastTestResult)
	for _, pattern := range []string{
		"unauthorized", "401", "403",
		"invalid token", "invalid_token", "invalid api key", "invalid_api_key",
		"expired token", "expired_token",
		"authentication", "permission denied",
	} {
		if strings.Contains(combined, pattern) {
			return true
		}
	}
	return false
}

// isOAuthAvailable returns true if the sandbox type supports OAuth sign-in
// and no custom base URL is configured (custom endpoints won't use standard OAuth).
func isOAuthAvailable(sb harness.ID, envFile string) bool {
	cfg, err := envconfig.Parse(envFile)
	if err != nil {
		return false
	}
	switch sb {
	case harness.Claude:
		return cfg.BaseURL == ""
	case harness.Codex:
		return cfg.OpenAIBaseURL == ""
	default:
		return false
	}
}
