// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/dotenv"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// Config holds the known configuration values from the .env file.
type Config struct {
	SecretStore            string // NEUTRON_SECRET_STORE (file or keyring)
	OAuthToken             string // CLAUDE_CODE_OAUTH_TOKEN
	APIKey                 string // ANTHROPIC_API_KEY
	AuthToken              string // ANTHROPIC_AUTH_TOKEN (gateway proxy token)
	BaseURL                string // ANTHROPIC_BASE_URL
	ServerAPIKey           string // NEUTRON_SERVER_API_KEY
	Model                  string // NEUTRON_MODEL, see harness.AccountOf
	TestModel              string // NEUTRON_TEST_MODEL (empty: Model)
	SmallModel             string // NEUTRON_SMALL_MODEL, for titles, summaries and commit messages (empty: see harness.Computer.Small)
	DefaultModel           string // CLAUDE_DEFAULT_MODEL
	MaxParallelTasks       int    // NEUTRON_MAX_PARALLEL (0 means use default)
	MaxTestParallelTasks   int    // NEUTRON_MAX_TEST_PARALLEL (0 means use default)
	MaxAgents              int    // NEUTRON_MAX_AGENTS global agent-process budget (0 means unlimited, unset the default)
	AgentNice              int    // NEUTRON_AGENT_NICE niceness for agent processes (0 means default, negative disables)
	OversightInterval      int    // NEUTRON_OVERSIGHT_INTERVAL in minutes (0 = disabled)
	ReviewForkCount        int    // NEUTRON_REVIEW_FORKS (0 means use default)
	ReviewMaxRounds        int    // NEUTRON_REVIEW_ROUNDS (0 means use default)
	ReviewCostCap          int    // NEUTRON_REVIEW_COST_CAP in tokens (0 means use default)
	AgentSessionWindowDays int    // NEUTRON_AGENT_SESSION_WINDOW_DAYS — default agent-session cost window (days); 0 = all time

	// OpenAI Codex sandbox fields.
	OpenAIAPIKey      string // OPENAI_API_KEY
	OpenAIBaseURL     string // OPENAI_BASE_URL
	CodexDefaultModel string // CODEX_DEFAULT_MODEL

	// Cursor sandbox fields.
	CursorAPIKey string // CURSOR_API_KEY

	// OpenCode sandbox fields. Provider auth is managed by the opencode CLI
	// itself (`opencode auth login`); only the server-mode password is read
	// here, for the future `opencode run --attach` warm-start path.
	OpenCodeServerPassword string // OPENCODE_SERVER_PASSWORD

	// Binaries are the places of the programs of harnesses that are not looked for in PATH,
	// each by the variable that its [harness.Program] names.
	Binaries        harness.Binaries
	TerminalEnabled bool // NEUTRON_TERMINAL_ENABLED ("true"/"false"), defaults to true when unset
	// KeepAwake keeps the computer from going to sleep by itself while the server runs.
	KeepAwake bool // NEUTRON_KEEP_AWAKE, true when unset
	// LookForUpdates asks once a day whether there is a newer release.
	LookForUpdates bool // NEUTRON_LOOK_FOR_UPDATES, true when unset

	// What the person is told while they do not look: that a task waits for them, and
	// that a branch fails.
	NotifyWaiting bool // NEUTRON_NOTIFY_WAITING
	NotifyFailing bool // NEUTRON_NOTIFY_FAILING
	// NotifyProduction does so when something is wrong with the released app.
	NotifyProduction bool // NEUTRON_NOTIFY_PRODUCTION
	// When they are told of their day.
	NotifyDay Morning // NEUTRON_NOTIFY_DAY

	// The GitHub App for the connection to GitHub, when it is not the public one.
	GitHubURL      string // NEUTRON_GITHUB_URL, of a GitHub Enterprise Server
	GitHubClientID string // NEUTRON_GITHUB_CLIENT_ID
	GitHubApp      string // NEUTRON_GITHUB_APP, the name in the address of its page
}

// knownKeys is the ordered list of keys managed by this package.
// This order determines where newly-appended keys appear in the file.
// ANTHROPIC_AUTH_TOKEN is only rewritten when migrating provider storage.
var knownKeys = []string{
	secretModeKey, secretBundleKey, "ANTHROPIC_AUTH_TOKEN",
	"CLAUDE_CODE_OAUTH_TOKEN",
	"ANTHROPIC_API_KEY",
	"ANTHROPIC_BASE_URL",
	"NEUTRON_SERVER_API_KEY",
	"OPENAI_API_KEY",
	"OPENAI_BASE_URL",
	"NEUTRON_MODEL",
	"NEUTRON_TEST_MODEL",
	"NEUTRON_SMALL_MODEL",
	"CLAUDE_DEFAULT_MODEL",
	"CODEX_DEFAULT_MODEL",
	"CURSOR_API_KEY",
	"OPENCODE_SERVER_PASSWORD",
	"NEUTRON_MAX_PARALLEL",
	"NEUTRON_MAX_TEST_PARALLEL",
	"NEUTRON_MAX_AGENTS",
	"NEUTRON_AGENT_NICE",
	"NEUTRON_OVERSIGHT_INTERVAL",
	"NEUTRON_REVIEW_FORKS",
	"NEUTRON_REVIEW_ROUNDS",
	"NEUTRON_REVIEW_COST_CAP",
	"NEUTRON_AGENT_SESSION_WINDOW_DAYS",
	"NEUTRON_HOST_CLAUDE_BINARY",
	"NEUTRON_HOST_CODEX_BINARY",
	"NEUTRON_HOST_CURSOR_BINARY",
	"NEUTRON_HOST_OPENCODE_BINARY",
	"NEUTRON_HOST_PI_BINARY",
	"NEUTRON_TERMINAL_ENABLED",
	"NEUTRON_KEEP_AWAKE",
	"NEUTRON_LOOK_FOR_UPDATES",
	"NEUTRON_NOTIFY_WAITING",
	"NEUTRON_NOTIFY_FAILING",
	"NEUTRON_NOTIFY_PRODUCTION",
	"NEUTRON_NOTIFY_DAY",
	"NEUTRON_GITHUB_URL",
	"NEUTRON_GITHUB_CLIENT_ID",
	"NEUTRON_GITHUB_APP",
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
		KeepAwake:              true,
		LookForUpdates:         true,
		AgentSessionWindowDays: 30,
		MaxAgents:              constants.DefaultMaxAgents,
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		k, v, ok := dotenv.ParseLine(line)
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
		case "NEUTRON_SERVER_API_KEY":
			cfg.ServerAPIKey = v
		case "NEUTRON_MODEL":
			cfg.Model = v
		case "NEUTRON_TEST_MODEL":
			cfg.TestModel = v
		case "NEUTRON_SMALL_MODEL":
			cfg.SmallModel = v
		case "CLAUDE_DEFAULT_MODEL":
			cfg.DefaultModel = v
		case "NEUTRON_MAX_PARALLEL":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.MaxParallelTasks = n
			}
		case "NEUTRON_MAX_TEST_PARALLEL":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.MaxTestParallelTasks = n
			}
		case "NEUTRON_MAX_AGENTS":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				cfg.MaxAgents = n
			}
		case "NEUTRON_AGENT_NICE":
			// Any int is valid: 0 keeps the backend default, negative disables
			// throttling, positive sets the niceness.
			if n, err := strconv.Atoi(v); err == nil {
				cfg.AgentNice = n
			}
		case "NEUTRON_OVERSIGHT_INTERVAL":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				cfg.OversightInterval = n
			}
		case "NEUTRON_REVIEW_FORKS":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.ReviewForkCount = n
			}
		case "NEUTRON_REVIEW_ROUNDS":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.ReviewMaxRounds = n
			}
		case "NEUTRON_REVIEW_COST_CAP":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.ReviewCostCap = n
			}
		case "NEUTRON_AGENT_SESSION_WINDOW_DAYS":
			// 0 means "all time"; negative values are rejected silently (keeps
			// the initialized default of 30).
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				cfg.AgentSessionWindowDays = n
			}
		case "NEUTRON_GITHUB_URL":
			cfg.GitHubURL = v
		case "NEUTRON_GITHUB_CLIENT_ID":
			cfg.GitHubClientID = v
		case "NEUTRON_GITHUB_APP":
			cfg.GitHubApp = v
		case "OPENAI_API_KEY":
			cfg.OpenAIAPIKey = v
		case "OPENAI_BASE_URL":
			cfg.OpenAIBaseURL = v
		case "CODEX_DEFAULT_MODEL":
			cfg.CodexDefaultModel = v
		case "CURSOR_API_KEY":
			cfg.CursorAPIKey = v
		case "OPENCODE_SERVER_PASSWORD":
			cfg.OpenCodeServerPassword = v
		case "NEUTRON_TERMINAL_ENABLED":
			cfg.TerminalEnabled = v != "false"
		case "NEUTRON_KEEP_AWAKE":
			cfg.KeepAwake = v != "false"
		case "NEUTRON_LOOK_FOR_UPDATES":
			cfg.LookForUpdates = v != "false"
		case "NEUTRON_NOTIFY_WAITING":
			cfg.NotifyWaiting = ParseBoolFlag(v)
		case "NEUTRON_NOTIFY_FAILING":
			cfg.NotifyFailing = ParseBoolFlag(v)
		case "NEUTRON_NOTIFY_PRODUCTION":
			cfg.NotifyProduction = ParseBoolFlag(v)
		case "NEUTRON_NOTIFY_DAY":
			cfg.NotifyDay = parseMorning(v)
		}
	}
	cfg.Binaries = harness.Binaries{}
	for _, id := range harness.All() {
		h, _ := harness.Lookup(id)
		if at := values[h.Program().Setting]; at != "" {
			cfg.Binaries[id] = at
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
// honor a user's expectation that `AUTH_URL=foo neutron run`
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
// the older NEUTRON_* flags that use `v == "true"` or `v != "false"`.
func ParseBoolFlag(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "yes":
		return true
	}
	return false
}

// Updates holds optional changes for each env key.
//
// Each pointer field controls how the corresponding key is handled:
//   - nil → leave the existing line unchanged
//   - non-nil, non-empty → set to the provided value
//   - non-nil, empty → remove the line (clear the value)
type Updates struct {
	SecretStore   *string
	OAuthToken    *string
	APIKey        *string
	BaseURL       *string
	ServerAPIKey  *string
	OpenAIAPIKey  *string
	OpenAIBaseURL *string
	CursorAPIKey  *string
	Model         *string
	TestModel     *string
	SmallModel    *string

	MaxParallel       *string
	MaxTestParallel   *string
	MaxAgents         *string
	AgentNice         *string
	ReviewForks       *string
	ReviewRounds      *string
	ReviewCostCap     *string
	OversightInterval *string
	TerminalEnabled   *string
	KeepAwake         *string
	LookForUpdates    *string
	NotifyWaiting     *string
	NotifyFailing     *string
	NotifyProduction  *string
	NotifyDay         *string
	GitHubURL         *string
	GitHubClientID    *string
	GitHubApp         *string
}

// Update merges changes into the env file at path.
// Keys not already present in the file are appended when non-empty.
// Comments and unrecognized keys are preserved verbatim.
func Update(path string, u Updates) error {
	updates := map[string]*string{
		secretModeKey:                u.SecretStore,
		"CLAUDE_CODE_OAUTH_TOKEN":    u.OAuthToken,
		"ANTHROPIC_API_KEY":          u.APIKey,
		"ANTHROPIC_BASE_URL":         u.BaseURL,
		"NEUTRON_SERVER_API_KEY":     u.ServerAPIKey,
		"OPENAI_API_KEY":             u.OpenAIAPIKey,
		"OPENAI_BASE_URL":            u.OpenAIBaseURL,
		"CURSOR_API_KEY":             u.CursorAPIKey,
		"NEUTRON_MODEL":              u.Model,
		"NEUTRON_TEST_MODEL":         u.TestModel,
		"NEUTRON_SMALL_MODEL":        u.SmallModel,
		"NEUTRON_MAX_PARALLEL":       u.MaxParallel,
		"NEUTRON_MAX_TEST_PARALLEL":  u.MaxTestParallel,
		"NEUTRON_MAX_AGENTS":         u.MaxAgents,
		"NEUTRON_AGENT_NICE":         u.AgentNice,
		"NEUTRON_REVIEW_FORKS":       u.ReviewForks,
		"NEUTRON_REVIEW_ROUNDS":      u.ReviewRounds,
		"NEUTRON_REVIEW_COST_CAP":    u.ReviewCostCap,
		"NEUTRON_OVERSIGHT_INTERVAL": u.OversightInterval,
		"NEUTRON_TERMINAL_ENABLED":   u.TerminalEnabled,
		"NEUTRON_KEEP_AWAKE":         u.KeepAwake,
		"NEUTRON_LOOK_FOR_UPDATES":   u.LookForUpdates,
		"NEUTRON_NOTIFY_WAITING":     u.NotifyWaiting,
		"NEUTRON_NOTIFY_FAILING":     u.NotifyFailing,
		"NEUTRON_NOTIFY_PRODUCTION":  u.NotifyProduction,
		"NEUTRON_NOTIFY_DAY":         u.NotifyDay,
		"NEUTRON_GITHUB_URL":         u.GitHubURL,
		"NEUTRON_GITHUB_CLIENT_ID":   u.GitHubClientID,
		"NEUTRON_GITHUB_APP":         u.GitHubApp,
	}
	return updateFile(path, updates)
}

// Set changes settings by their names. An empty value takes the line of one out, also when
// this package does not know the name.
func Set(path string, values map[string]string) error {
	updates := map[string]*string{}
	for name, value := range values {
		updates[name] = &value
	}
	return updateFile(path, updates)
}

// updateFile reads the env file at path and applies the given updates map.
// It delegates to updateRawWithUpdates after reading the file contents.
func updateFile(path string, updates map[string]*string) error {
	envMu.Lock()
	defer envMu.Unlock()
	raw, err := wholefile.Read(path)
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
