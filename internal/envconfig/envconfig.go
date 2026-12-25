// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// Config holds the known configuration values from the .env file.
type Config struct {
	SecretStore            string // WALLFACER_SECRET_STORE (file or keyring)
	OAuthToken             string // CLAUDE_CODE_OAUTH_TOKEN
	APIKey                 string // ANTHROPIC_API_KEY
	AuthToken              string // ANTHROPIC_AUTH_TOKEN (gateway proxy token)
	BaseURL                string // ANTHROPIC_BASE_URL
	ServerAPIKey           string // WALLFACER_SERVER_API_KEY
	DefaultModel           string // CLAUDE_DEFAULT_MODEL
	TitleModel             string // CLAUDE_TITLE_MODEL
	MaxParallelTasks       int    // WALLFACER_MAX_PARALLEL (0 means use default)
	MaxTestParallelTasks   int    // WALLFACER_MAX_TEST_PARALLEL (0 means use default)
	MaxAgents              int    // WALLFACER_MAX_AGENTS global agent-process budget (0 means unlimited, unset the default)
	AgentNice              int    // WALLFACER_AGENT_NICE niceness for agent processes (0 means default, negative disables)
	OversightInterval      int    // WALLFACER_OVERSIGHT_INTERVAL in minutes (0 = disabled)
	ArchivedTasksPerPage   int    // WALLFACER_ARCHIVED_TASKS_PER_PAGE (0 means use default)
	ReviewForkCount        int    // WALLFACER_REVIEW_FORKS (0 means use default)
	ReviewMaxRounds        int    // WALLFACER_REVIEW_ROUNDS (0 means use default)
	ReviewCostCap          int    // WALLFACER_REVIEW_COST_CAP in tokens (0 means use default)
	AgentSessionWindowDays int    // WALLFACER_AGENT_SESSION_WINDOW_DAYS (deprecated alias: WALLFACER_PLANNING_WINDOW_DAYS) — default agent-session cost window (days); 0 = all time

	// OpenAI Codex sandbox fields.
	OpenAIAPIKey      string // OPENAI_API_KEY
	OpenAIBaseURL     string // OPENAI_BASE_URL
	CodexDefaultModel string // CODEX_DEFAULT_MODEL
	CodexTitleModel   string // CODEX_TITLE_MODEL

	// Cursor sandbox fields.
	CursorAPIKey string // CURSOR_API_KEY

	// OpenCode sandbox fields. Provider auth is managed by the opencode CLI
	// itself (`opencode auth login`); only the server-mode password is read
	// here, for the future `opencode run --attach` warm-start path.
	OpenCodeServerPassword string // OPENCODE_SERVER_PASSWORD

	DefaultSandbox        harness.ID // WALLFACER_DEFAULT_SANDBOX
	ImplementationSandbox harness.ID // WALLFACER_SANDBOX_IMPLEMENTATION
	TestingSandbox        harness.ID // WALLFACER_SANDBOX_TESTING
	TitleSandbox          harness.ID // WALLFACER_SANDBOX_TITLE
	OversightSandbox      harness.ID // WALLFACER_SANDBOX_OVERSIGHT
	CommitMessageSandbox  harness.ID // WALLFACER_SANDBOX_COMMIT_MESSAGE

	HostClaudeBinary   string // WALLFACER_HOST_CLAUDE_BINARY, optional override of $PATH lookup
	HostCodexBinary    string // WALLFACER_HOST_CODEX_BINARY, optional override of $PATH lookup
	HostCursorBinary   string // WALLFACER_HOST_CURSOR_BINARY, optional override of $PATH lookup
	HostOpenCodeBinary string // WALLFACER_HOST_OPENCODE_BINARY, optional override of $PATH lookup
	HostPiBinary       string // WALLFACER_HOST_PI_BINARY, optional override of $PATH lookup
	TerminalEnabled    bool   // WALLFACER_TERMINAL_ENABLED ("true"/"false"), defaults to true when unset

	Workspaces []string // WALLFACER_WORKSPACES (path-list separated absolute paths)

	// The GitHub App for the connection to GitHub, when it is not the public one.
	GitHubURL      string // WALLFACER_GITHUB_URL, of a GitHub Enterprise Server
	GitHubClientID string // WALLFACER_GITHUB_CLIENT_ID
	GitHubApp      string // WALLFACER_GITHUB_APP, the name in the address of its page

	// Cloud marks a hosted deployment: sign-in is forced on every route
	// and the SPA boots in cloud mode, which turns on its cloud-only
	// surfaces. Sourced from WALLFACER_CLOUD; parsed here so the CLI
	// entry point reads a single config surface.
	Cloud bool // WALLFACER_CLOUD ("true"/"1"/"yes", case-insensitive)
}

// knownKeys is the ordered list of keys managed by this package.
// This order determines where newly-appended keys appear in the file.
// ANTHROPIC_AUTH_TOKEN is only rewritten when migrating provider storage.
var knownKeys = []string{
	secretModeKey, secretBundleKey, "ANTHROPIC_AUTH_TOKEN",
	"CLAUDE_CODE_OAUTH_TOKEN",
	"ANTHROPIC_API_KEY",
	"ANTHROPIC_BASE_URL",
	"WALLFACER_SERVER_API_KEY",
	"OPENAI_API_KEY",
	"OPENAI_BASE_URL",
	"CLAUDE_DEFAULT_MODEL",
	"CLAUDE_TITLE_MODEL",
	"CODEX_DEFAULT_MODEL",
	"CODEX_TITLE_MODEL",
	"CURSOR_API_KEY",
	"OPENCODE_SERVER_PASSWORD",
	"WALLFACER_MAX_PARALLEL",
	"WALLFACER_MAX_TEST_PARALLEL",
	"WALLFACER_MAX_AGENTS",
	"WALLFACER_AGENT_NICE",
	"WALLFACER_OVERSIGHT_INTERVAL",
	"WALLFACER_ARCHIVED_TASKS_PER_PAGE",
	"WALLFACER_REVIEW_FORKS",
	"WALLFACER_REVIEW_ROUNDS",
	"WALLFACER_REVIEW_COST_CAP",
	"WALLFACER_AGENT_SESSION_WINDOW_DAYS",
	"WALLFACER_PLANNING_WINDOW_DAYS",
	"WALLFACER_DEFAULT_SANDBOX",
	"WALLFACER_SANDBOX_IMPLEMENTATION",
	"WALLFACER_SANDBOX_TESTING",
	"WALLFACER_SANDBOX_TITLE",
	"WALLFACER_SANDBOX_OVERSIGHT",
	"WALLFACER_SANDBOX_COMMIT_MESSAGE",
	"WALLFACER_HOST_CLAUDE_BINARY",
	"WALLFACER_HOST_CODEX_BINARY",
	"WALLFACER_HOST_CURSOR_BINARY",
	"WALLFACER_HOST_OPENCODE_BINARY",
	"WALLFACER_HOST_PI_BINARY",
	"WALLFACER_TERMINAL_ENABLED",
	"WALLFACER_WORKSPACES",
	"WALLFACER_CLOUD",
	"WALLFACER_GITHUB_URL",
	"WALLFACER_GITHUB_CLIENT_ID",
	"WALLFACER_GITHUB_APP",
}

// Parse reads the env file at path and returns the known configuration values.
// Lines that are blank or start with "#" are ignored. Unknown keys are skipped.
func Parse(path string) (Config, error) {
	raw, values, err := readConfigFile(path)
	if err != nil {
		return Config{}, err
	}
	// TerminalEnabled defaults to true; only an explicit "false" value in the
	// file disables it. This opt-out semantic means a missing key preserves the
	// safer default (feature enabled).
	//
	// AgentSessionWindowDays defaults to 30 so the agent-session cost period
	// picker opens on a sensible "last month" view when the user hasn't
	// configured anything. An explicit 0 in the file still means "all time".
	//
	// MaxAgents is bounded by default, because the automation of every
	// workspace runs at the same time. An explicit 0 removes the bound.
	cfg := Config{
		SecretStore:            "file",
		TerminalEnabled:        true,
		AgentSessionWindowDays: 30,
		MaxAgents:              constants.DefaultMaxAgents,
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		k, v, ok := parseEnvLine(line)
		if !ok {
			continue
		}
		switch k {
		case secretModeKey:
			cfg.SecretStore = v
		case "CLAUDE_CODE_OAUTH_TOKEN":
			cfg.OAuthToken = v
		case "ANTHROPIC_API_KEY":
			cfg.APIKey = v
		case "ANTHROPIC_AUTH_TOKEN":
			cfg.AuthToken = v
		case "ANTHROPIC_BASE_URL":
			cfg.BaseURL = v
		case "WALLFACER_SERVER_API_KEY":
			cfg.ServerAPIKey = v
		case "CLAUDE_DEFAULT_MODEL":
			cfg.DefaultModel = v
		case "CLAUDE_TITLE_MODEL":
			cfg.TitleModel = v
		case "WALLFACER_MAX_PARALLEL":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.MaxParallelTasks = n
			}
		case "WALLFACER_MAX_TEST_PARALLEL":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.MaxTestParallelTasks = n
			}
		case "WALLFACER_MAX_AGENTS":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				cfg.MaxAgents = n
			}
		case "WALLFACER_AGENT_NICE":
			// Any int is valid: 0 keeps the backend default, negative disables
			// throttling, positive sets the niceness.
			if n, err := strconv.Atoi(v); err == nil {
				cfg.AgentNice = n
			}
		case "WALLFACER_OVERSIGHT_INTERVAL":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				cfg.OversightInterval = n
			}
		case "WALLFACER_ARCHIVED_TASKS_PER_PAGE":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.ArchivedTasksPerPage = n
			}
		case "WALLFACER_REVIEW_FORKS":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.ReviewForkCount = n
			}
		case "WALLFACER_REVIEW_ROUNDS":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.ReviewMaxRounds = n
			}
		case "WALLFACER_REVIEW_COST_CAP":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.ReviewCostCap = n
			}
		case "WALLFACER_AGENT_SESSION_WINDOW_DAYS", "WALLFACER_PLANNING_WINDOW_DAYS":
			// 0 means "all time"; negative values are rejected silently (keeps
			// the initialized default of 30). WALLFACER_PLANNING_WINDOW_DAYS is
			// the deprecated alias; when both appear, file order decides.
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				cfg.AgentSessionWindowDays = n
			}
		case "WALLFACER_GITHUB_URL":
			cfg.GitHubURL = v
		case "WALLFACER_GITHUB_CLIENT_ID":
			cfg.GitHubClientID = v
		case "WALLFACER_GITHUB_APP":
			cfg.GitHubApp = v
		case "OPENAI_API_KEY":
			cfg.OpenAIAPIKey = v
		case "OPENAI_BASE_URL":
			cfg.OpenAIBaseURL = v
		case "CODEX_DEFAULT_MODEL":
			cfg.CodexDefaultModel = v
		case "CODEX_TITLE_MODEL":
			cfg.CodexTitleModel = v
		case "CURSOR_API_KEY":
			cfg.CursorAPIKey = v
		case "OPENCODE_SERVER_PASSWORD":
			cfg.OpenCodeServerPassword = v
		case "WALLFACER_DEFAULT_SANDBOX":
			cfg.DefaultSandbox = harness.NormalizeID(v)
		case "WALLFACER_SANDBOX_IMPLEMENTATION":
			cfg.ImplementationSandbox = harness.NormalizeID(v)
		case "WALLFACER_SANDBOX_TESTING":
			cfg.TestingSandbox = harness.NormalizeID(v)
		case "WALLFACER_SANDBOX_TITLE":
			cfg.TitleSandbox = harness.NormalizeID(v)
		case "WALLFACER_SANDBOX_OVERSIGHT":
			cfg.OversightSandbox = harness.NormalizeID(v)
		case "WALLFACER_SANDBOX_COMMIT_MESSAGE":
			cfg.CommitMessageSandbox = harness.NormalizeID(v)
		case "WALLFACER_HOST_CLAUDE_BINARY":
			cfg.HostClaudeBinary = v
		case "WALLFACER_HOST_CODEX_BINARY":
			cfg.HostCodexBinary = v
		case "WALLFACER_HOST_CURSOR_BINARY":
			cfg.HostCursorBinary = v
		case "WALLFACER_HOST_OPENCODE_BINARY":
			cfg.HostOpenCodeBinary = v
		case "WALLFACER_HOST_PI_BINARY":
			cfg.HostPiBinary = v
		case "WALLFACER_TERMINAL_ENABLED":
			cfg.TerminalEnabled = v != "false"
		case "WALLFACER_WORKSPACES":
			cfg.Workspaces = ParseWorkspaces(v)
		case "WALLFACER_CLOUD":
			cfg.Cloud = ParseBoolFlag(v)
		}
	}
	cfg.OAuthToken = values["CLAUDE_CODE_OAUTH_TOKEN"]
	cfg.APIKey = values["ANTHROPIC_API_KEY"]
	cfg.AuthToken = values["ANTHROPIC_AUTH_TOKEN"]
	cfg.OpenAIAPIKey = values["OPENAI_API_KEY"]
	cfg.CursorAPIKey = values["CURSOR_API_KEY"]
	cfg.OpenCodeServerPassword = values["OPENCODE_SERVER_PASSWORD"]
	return cfg, nil
}

// ReadRaw returns the full set of key-value pairs declared in an env file,
// without applying the type-aware decoding that Parse does. Unknown keys
// are preserved, so callers that need values not yet modeled in Config
// (e.g. OIDC AUTH_* vars handled by an external package) can read them
// without round-tripping through a separate parser. Lines that don't
// match KEY=VALUE are skipped silently, matching Parse's semantics.
func ReadRaw(path string) (map[string]string, error) {
	_, values, err := readConfigFile(path)
	return values, err
}

// Lookup returns the value for key from shell env (os.Getenv) when set,
// otherwise the value from the .env file map. Used at server boot to
// honor a user's expectation that `WALLFACER_CLOUD=foo wallfacer run`
// takes precedence over the same key in ~/.wallfacer/.env while also
// letting users drop the key in the file and leave the shell clean.
func Lookup(envFile map[string]string, key string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return envFile[key]
}

// ParseBoolFlag accepts the common truthy spellings used in environment
// variables: "true", "1", and "yes" (all case-insensitive). Everything
// else — including empty, "false", "0", "no" — parses as false. Used by
// flags that are explicitly documented as accepting "true/1/yes", not
// the older WALLFACER_* flags that use `v == "true"` or `v != "false"`.
// Exported so callers can apply the same semantics to shell-env
// overrides (e.g. `WALLFACER_CLOUD=true wallfacer run`).
func ParseBoolFlag(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "yes":
		return true
	}
	return false
}

// ParseWorkspaces decodes WALLFACER_WORKSPACES from an OS path-list formatted
// string (':' on Unix, ';' on Windows), trimming empty entries.
func ParseWorkspaces(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := filepath.SplitList(raw)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, part)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// FormatWorkspaces encodes workspaces for WALLFACER_WORKSPACES using the OS
// path-list separator.
func FormatWorkspaces(workspaces []string) string {
	if len(workspaces) == 0 {
		return ""
	}
	return strings.Join(workspaces, string(os.PathListSeparator))
}

// SandboxByActivity returns the per-activity sandbox type overrides derived from config.
func (c Config) SandboxByActivity() map[store.SandboxActivity]harness.ID {
	out := map[store.SandboxActivity]harness.ID{}
	if c.ImplementationSandbox != "" {
		out[store.SandboxActivityImplementation] = c.ImplementationSandbox
	}
	if c.TestingSandbox != "" {
		out[store.SandboxActivityTesting] = c.TestingSandbox
	}
	if c.TitleSandbox != "" {
		out[store.SandboxActivityTitle] = c.TitleSandbox
	}
	if c.OversightSandbox != "" {
		out[store.SandboxActivityOversight] = c.OversightSandbox
	}
	if c.CommitMessageSandbox != "" {
		out[store.SandboxActivityCommitMessage] = c.CommitMessageSandbox
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// HarnessFor returns the harness that does the activity for a task that names
// none itself: that of the activity, else the default one of the settings, else
// the one Wallfacer comes with.
func (c Config) HarnessFor(activity store.SandboxActivity) harness.ID {
	return cmp.Or(c.SandboxByActivity()[activity], c.DefaultSandbox, harness.Default())
}

// parseEnvLine parses a single .env line in a permissive way:
// - trims whitespace
// - ignores blank and comment-only lines
// - accepts leading "export " prefix
// - supports inline comments after quoted/unquoted values
// - preserves literal '#' inside quoted strings
func parseEnvLine(line string) (key, value string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}

	if after, ok0 := strings.CutPrefix(line, "export "); ok0 {
		line = strings.TrimSpace(after)
	}

	k, v, hasEquals := strings.Cut(line, "=")
	if !hasEquals {
		return "", "", false
	}

	k = strings.TrimSpace(k)
	v = strings.TrimSpace(stripEnvInlineComment(v))
	v = unquote(v)
	if k == "CLAUDE_CODE_OAUTH_TOKEN" && v == "your-oauth-token-here" {
		return "", "", false
	}
	return k, v, true
}

// stripEnvInlineComment removes a trailing # comment from a value string,
// respecting single and double quotes so that hash characters inside quoted
// regions are preserved literally.
func stripEnvInlineComment(v string) string {
	inSingleQuote := false
	inDoubleQuote := false
	escapeNext := false

	for i := 0; i < len(v); i++ {
		c := v[i]

		if escapeNext {
			escapeNext = false
			continue
		}
		if c == '\\' && inDoubleQuote {
			escapeNext = true
			continue
		}

		switch c {
		case '\'':
			if !inDoubleQuote {
				inSingleQuote = !inSingleQuote
			}
		case '"':
			if !inSingleQuote {
				inDoubleQuote = !inDoubleQuote
			}
		case '#':
			if !inSingleQuote && !inDoubleQuote {
				return strings.TrimSpace(v[:i])
			}
		}
	}

	return strings.TrimSpace(v)
}

// Updates holds optional changes for each env key.
//
// Each pointer field controls how the corresponding key is handled:
//   - nil → leave the existing line unchanged
//   - non-nil, non-empty → set to the provided value
//   - non-nil, empty → remove the line (clear the value)
type Updates struct {
	SecretStore          *string
	OAuthToken           *string
	APIKey               *string
	BaseURL              *string
	ServerAPIKey         *string
	OpenAIAPIKey         *string
	OpenAIBaseURL        *string
	CursorAPIKey         *string
	DefaultModel         *string
	TitleModel           *string
	CodexDefaultModel    *string
	CodexTitleModel      *string
	MaxParallel          *string
	MaxTestParallel      *string
	MaxAgents            *string
	AgentNice            *string
	ReviewForks          *string
	ReviewRounds         *string
	ReviewCostCap        *string
	OversightInterval    *string
	ArchivedTasksPerPage *string
	TerminalEnabled      *string
	Workspaces           *string
	GitHubURL            *string
	GitHubClientID       *string
	GitHubApp            *string
}

// Update merges changes into the env file at path.
// Keys not already present in the file are appended when non-empty.
// Comments and unrecognized keys are preserved verbatim.
func Update(path string, u Updates) error {
	updates := map[string]*string{
		secretModeKey:                       u.SecretStore,
		"CLAUDE_CODE_OAUTH_TOKEN":           u.OAuthToken,
		"ANTHROPIC_API_KEY":                 u.APIKey,
		"ANTHROPIC_BASE_URL":                u.BaseURL,
		"WALLFACER_SERVER_API_KEY":          u.ServerAPIKey,
		"OPENAI_API_KEY":                    u.OpenAIAPIKey,
		"OPENAI_BASE_URL":                   u.OpenAIBaseURL,
		"CURSOR_API_KEY":                    u.CursorAPIKey,
		"CLAUDE_DEFAULT_MODEL":              u.DefaultModel,
		"CLAUDE_TITLE_MODEL":                u.TitleModel,
		"CODEX_DEFAULT_MODEL":               u.CodexDefaultModel,
		"CODEX_TITLE_MODEL":                 u.CodexTitleModel,
		"WALLFACER_MAX_PARALLEL":            u.MaxParallel,
		"WALLFACER_MAX_TEST_PARALLEL":       u.MaxTestParallel,
		"WALLFACER_MAX_AGENTS":              u.MaxAgents,
		"WALLFACER_AGENT_NICE":              u.AgentNice,
		"WALLFACER_REVIEW_FORKS":            u.ReviewForks,
		"WALLFACER_REVIEW_ROUNDS":           u.ReviewRounds,
		"WALLFACER_REVIEW_COST_CAP":         u.ReviewCostCap,
		"WALLFACER_OVERSIGHT_INTERVAL":      u.OversightInterval,
		"WALLFACER_ARCHIVED_TASKS_PER_PAGE": u.ArchivedTasksPerPage,
		"WALLFACER_TERMINAL_ENABLED":        u.TerminalEnabled,
		"WALLFACER_WORKSPACES":              u.Workspaces,
		"WALLFACER_GITHUB_URL":              u.GitHubURL,
		"WALLFACER_GITHUB_CLIENT_ID":        u.GitHubClientID,
		"WALLFACER_GITHUB_APP":              u.GitHubApp,
	}
	return updateFile(path, updates)
}

// Retired holds settings that this version has at another place.
type Retired struct {
	// AutoPush was the switch for all workspaces to push what automation commits.
	AutoPush bool
	keys     []string // that are in the file
}

// ReadRetired returns the settings of an env file that have moved.
func ReadRetired(path string) (Retired, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Retired{}, fmt.Errorf("read env file: %w", err)
	}
	var r Retired
	for line := range strings.Lines(string(raw)) {
		switch key, value, _ := parseEnvLine(line); key {
		case "WALLFACER_AUTO_PUSH":
			r.AutoPush = value == "true"
			r.keys = append(r.keys, key)
		case "WALLFACER_AUTO_PUSH_THRESHOLD":
			r.keys = append(r.keys, key)
		}
	}
	return r, nil
}

// Remove takes the settings out of the env file, once they are at their place.
func (r Retired) Remove(path string) error {
	if len(r.keys) == 0 {
		return nil
	}
	gone := map[string]*string{}
	for _, key := range r.keys {
		gone[key] = new(string)
	}
	return updateFile(path, gone)
}

// UpdateSandboxSettings merges global sandbox-routing settings into the env file.
// defaultSandbox controls WALLFACER_DEFAULT_SANDBOX.
// sandboxByActivity supports keys: implementation, testing, title,
// oversight, commit_message.
func UpdateSandboxSettings(path string, defaultSandbox *harness.ID, sandboxByActivity map[store.SandboxActivity]harness.ID) error {
	var impl, test, title, oversight, commit *string
	var defaultSandboxValue *string
	if sandboxByActivity != nil {
		// Two-phase approach: start with all activity pointers set to empty strings,
		// which means "clear the line from the file". Then overwrite only the
		// activities present in the caller's map with their actual values.
		// This ensures that omitted activities are actively removed rather than
		// silently left stale.
		emptyImpl, emptyTest := "", ""
		emptyTitle, emptyOversight, emptyCommit := "", "", ""
		impl, test = &emptyImpl, &emptyTest
		title, oversight, commit = &emptyTitle, &emptyOversight, &emptyCommit

		if v, ok := sandboxByActivity[store.SandboxActivityImplementation]; ok {
			s := string(harness.NormalizeID(string(v)))
			impl = &s
		}
		if v, ok := sandboxByActivity[store.SandboxActivityTesting]; ok {
			s := string(harness.NormalizeID(string(v)))
			test = &s
		}
		if v, ok := sandboxByActivity[store.SandboxActivityTitle]; ok {
			s := string(harness.NormalizeID(string(v)))
			title = &s
		}
		if v, ok := sandboxByActivity[store.SandboxActivityOversight]; ok {
			s := string(harness.NormalizeID(string(v)))
			oversight = &s
		}
		if v, ok := sandboxByActivity[store.SandboxActivityCommitMessage]; ok {
			s := string(harness.NormalizeID(string(v)))
			commit = &s
		}
	}

	if defaultSandbox != nil {
		s := string(harness.NormalizeID(string(*defaultSandbox)))
		defaultSandboxValue = &s
	}

	updates := map[string]*string{
		"WALLFACER_DEFAULT_SANDBOX":        defaultSandboxValue,
		"WALLFACER_SANDBOX_IMPLEMENTATION": impl,
		"WALLFACER_SANDBOX_TESTING":        test,
		"WALLFACER_SANDBOX_TITLE":          title,
		"WALLFACER_SANDBOX_OVERSIGHT":      oversight,
		"WALLFACER_SANDBOX_COMMIT_MESSAGE": commit,
	}
	return updateFile(path, updates)
}

// updateFile reads the env file at path and applies the given updates map.
// It delegates to updateRawWithUpdates after reading the file contents.
func updateFile(path string, updates map[string]*string) error {
	envMu.Lock()
	defer envMu.Unlock()
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read env file: %w", err)
	}
	return updateSecrets(path, raw, updates, false)
}

// renderUpdates returns the content of an env file with the updates made: a key
// changes where it stands, an empty value removes its line, and a new key is
// appended in the order of knownKeys. Every other line stays as it is.
func renderUpdates(raw []byte, updates map[string]*string) []byte {
	lines := strings.Split(string(raw), "\n")
	seen := map[string]bool{}
	// Indices blanked by the clear phase below; only these are dropped during
	// cleanup so pre-existing blank separators in the file are preserved.
	blanked := map[int]bool{}

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || trimmed == "" {
			continue
		}
		k, _, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(k), "export "))
		ptr, known := updates[k]
		if !known {
			continue
		}
		seen[k] = true
		if ptr == nil {
			// No change requested.
			continue
		}
		if *ptr == "" {
			// Clear: remove the line by blanking it.
			lines[i] = ""
			blanked[i] = true
		} else {
			lines[i] = k + "=" + quoteEnvValue(*ptr)
		}
	}

	// Append new keys (in stable order) that weren't already in the file.
	for _, k := range knownKeys {
		ptr, ok := updates[k]
		if !ok {
			continue
		}
		if seen[k] || ptr == nil || *ptr == "" {
			continue
		}
		lines = append(lines, k+"="+quoteEnvValue(*ptr))
	}

	// Drop only the lines blanked by the clear phase, then ensure a single
	// trailing newline. Pre-existing blank separators are left intact.
	var kept []string
	for idx, l := range lines {
		if blanked[idx] {
			continue
		}
		kept = append(kept, l)
	}
	content := strings.TrimRight(strings.Join(kept, "\n"), "\n") + "\n"

	return []byte(content)
}

// quoteEnvValue keeps simple tokens readable and encodes values that could be
// parsed as comments, multiple lines, or quoted strings without changing them.
func quoteEnvValue(v string) string {
	if strings.ContainsAny(v, " \t\r\n#'\"\\") {
		return strconv.Quote(v)
	}
	return v
}

// unquote decodes double-quoted values and strips literal single quotes.
// Invalid escape sequences retain the historical literal parsing behavior.
func unquote(v string) string {
	if len(v) >= 2 {
		if v[0] == '"' && v[len(v)-1] == '"' {
			if decoded, err := strconv.Unquote(v); err == nil {
				return decoded
			}
		}
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			return v[1 : len(v)-1]
		}
	}
	return v
}

// MaskToken returns a redacted representation of a token for display.
// Short or empty tokens are fully masked.
func MaskToken(v string) string {
	if v == "" {
		return ""
	}
	if len(v) <= 8 {
		return strings.Repeat("*", len(v))
	}
	return v[:4] + "..." + v[len(v)-4:] // utf8-safe: secret values are ASCII
}
