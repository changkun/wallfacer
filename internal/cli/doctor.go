// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
)

// RunDoctor implements the `wallfacer doctor` subcommand.
// It displays configuration paths, checks prerequisites, and reports
// whether credentials, agent backends, and git are ready. Items marked
// [!] need attention; [ ] are optional.
func RunDoctor(configDir string, args []string) {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	_ = fs.Parse(args)

	fmt.Printf("wallfacer doctor (%s)\n\n", versionName())

	issues := 0
	envFile := defaultEnvFile(configDir)

	// --- Paths ---
	fmt.Printf("Config directory:  %s\n", configDir)
	fmt.Printf("Data directory:    %s\n", cmp.Or(os.Getenv("DATA_DIR"), filepath.Join(configDir, "data")))
	fmt.Printf("Env file:          %s\n", envFile)
	fmt.Printf("Prompts dir:       %s\n", filepath.Join(configDir, "prompts"))
	fmt.Println()

	// --- Config directory ---
	if info, err := os.Stat(configDir); err != nil {
		fmt.Printf("[ ] No config directory yet; 'wallfacer run' makes it\n")
	} else if !info.IsDir() {
		fmt.Printf("[!] %s exists but is not a directory\n", configDir)
		issues++
	} else {
		fmt.Printf("[ok] Config directory exists\n")
	}

	// --- .env file ---
	vals, err := envconfig.ReadRaw(envFile)
	switch {
	case os.IsNotExist(err):
		fmt.Printf("[ ] No env file yet; 'wallfacer run' makes it\n")
	case err != nil:
		fmt.Printf("[!] Cannot read env configuration: %v\n", err)
		issues++
	default:
		fmt.Printf("[ok] Env file and credential storage readable\n")
	}

	// --- Claude Code credentials ---
	fmt.Println()
	fmt.Println("Claude Code:")
	oauthToken := vals["CLAUDE_CODE_OAUTH_TOKEN"]
	apiKey := vals["ANTHROPIC_API_KEY"]
	switch {
	case oauthToken != "" && oauthToken != "your-oauth-token-here":
		fmt.Printf("[ok] CLAUDE_CODE_OAUTH_TOKEN is set (%s)\n", envconfig.MaskToken(oauthToken))
	case apiKey != "":
		fmt.Printf("[ok] ANTHROPIC_API_KEY is set (%s)\n", envconfig.MaskToken(apiKey))
	default:
		// Without one the program claude uses its own sign-in, which only it can check.
		fmt.Printf("[ ] No Claude credential set; Claude Code uses its own sign-in on this computer\n")
		fmt.Printf("    A token or an API key can be set in the console under Settings › Harness, and tested there.\n")
	}
	printOptionalVar(vals, "ANTHROPIC_BASE_URL", "using default")
	printOptionalVar(vals, "CLAUDE_DEFAULT_MODEL", "using Claude Code default")
	printOptionalVar(vals, "CLAUDE_TITLE_MODEL", "falls back to default model")

	// --- Codex credentials ---
	fmt.Println()
	fmt.Println("Codex:")
	if openAIKey := vals["OPENAI_API_KEY"]; openAIKey != "" {
		fmt.Printf("[ok] OPENAI_API_KEY is set (%s)\n", envconfig.MaskToken(openAIKey))
	} else {
		fmt.Printf("[ ] OPENAI_API_KEY not set\n")
	}
	printOptionalVar(vals, "OPENAI_BASE_URL", "using OpenAI default")
	printOptionalVar(vals, "CODEX_DEFAULT_MODEL", "using Codex default")
	printOptionalVar(vals, "CODEX_TITLE_MODEL", "falls back to CODEX_DEFAULT_MODEL")

	fmt.Println()
	settings, _ := envconfig.Parse(envFile) // a file that cannot be read is named above
	issues += checkPrograms(settings.Binaries)

	// --- Git ---
	fmt.Println()
	if gitPath, err := exec.LookPath("git"); err != nil {
		fmt.Printf("[!] Git not found\n")
		fmt.Printf("    Git is needed for worktrees, diffs, and auto-push.\n")
		issues++
	} else {
		out, _ := cmdexec.New(gitPath, "--version").Output()
		fmt.Printf("[ok] %s\n", out)
	}

	// --- Summary ---
	fmt.Println()
	if issues == 0 {
		fmt.Printf("All checks passed. Ready to run.\n")
	} else {
		fmt.Printf("%d issue(s) found. Fix the items marked [!] above.\n", issues)
	}
}

// printOptionalVar prints the value of an optional env variable or a
// "not set" note with the given fallback description.
func printOptionalVar(vals map[string]string, key, fallback string) {
	if v := vals[key]; v != "" {
		fmt.Printf("[ok] %s = %s\n", key, v)
	} else {
		fmt.Printf("[ ] %s not set (%s)\n", key, fallback)
	}
}

// checkPrograms looks for the programs of the harnesses and asks each for its version. It
// returns the number of faults: only the one of the default harness has to be there.
func checkPrograms(places harness.Binaries) int {
	faults := 0
	for _, id := range harness.All() {
		h, _ := harness.Lookup(id)
		program, mark := h.Program(), "[ ]"
		if harness.InProcess(id) {
			continue
		}
		if id == harness.Default() {
			mark = "[!]"
		}
		found, err := places.Find(id)
		if err != nil {
			fmt.Printf("%s %s: %v\n", mark, program.Name, err)
			fmt.Printf("    Install it: %s\n", cmp.Or(program.Install, program.Page))
		} else {
			var version string
			fmt.Printf("[ok] %s: %s\n", program.Name, found)
			if version, err = cliVersion(found); err == nil {
				fmt.Printf("     %s\n", strings.TrimSpace(version))
			} else {
				fmt.Printf("%s %s does not say its version: %v\n", mark, program.Name, err)
			}
		}
		if err != nil && id == harness.Default() {
			faults++
		}
	}
	return faults
}

// cliVersion runs `<bin> --version` with a short timeout so a hung binary
// can't stall doctor. Returns stdout on success.
func cliVersion(bin string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := cmdexec.New(bin, "--version").WithContext(ctx).Output()
	if err != nil {
		return "", err
	}
	return out, nil
}
