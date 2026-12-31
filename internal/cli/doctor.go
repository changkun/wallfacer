// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/edge"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/migrate"
)

// RunDoctor implements the `wallfacer doctor` subcommand. It shows where everything is kept,
// and whether an agent can work here. A line with [!] names something to repair, and one with
// [ ] something that is not there and need not be.
func RunDoctor(configDir string, args []string) {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	place := placeFlags(fs)
	_ = fs.Parse(args) // it ends the process
	at := place(configDir)

	fmt.Printf("wallfacer doctor (%s)\n\n", versionName())
	fmt.Printf("Config directory:  %s\n", at.Config)
	fmt.Printf("Data directory:    %s\n", at.Data)
	fmt.Printf("Env file:          %s\n", at.EnvFile)
	fmt.Printf("Instructions dir:  %s\n", filepath.Join(at.Config, "prompts"))
	fmt.Println()
	issues := checkFiles(at.Config, at.EnvFile)
	issues += checkForm(at)
	fmt.Println()
	issues += checkAccounts(at)
	fmt.Println()
	issues += checkGit()
	fmt.Println()
	if issues == 0 {
		fmt.Printf("All checks passed. Ready to run.\n")
	} else {
		fmt.Printf("%d issue(s) found. Fix the items marked [!] above.\n", issues)
	}
}

// checkFiles returns the number of faults, as the other checks do.
func checkFiles(configDir, envFile string) (faults int) {
	if info, err := os.Stat(configDir); err != nil {
		fmt.Printf("[ ] No config directory yet; 'wallfacer run' makes it\n")
	} else if !info.IsDir() {
		fmt.Printf("[!] %s exists but is not a directory\n", configDir)
		faults++
	} else {
		fmt.Printf("[ok] Config directory exists\n")
	}

	switch _, err := envconfig.ReadRaw(envFile); {
	case os.IsNotExist(err):
		fmt.Printf("[ ] No env file yet; 'wallfacer run' makes it\n")
	case err != nil:
		fmt.Printf("[!] Cannot read env configuration: %v\n", err)
		faults++
	default:
		fmt.Printf("[ok] Env file and credential storage readable\n")
	}
	return faults
}

// checkForm says whether an earlier or a later version has written what is stored.
func checkForm(p backup.Place) (faults int) {
	switch due, err := migrate.Due(p); {
	case err != nil:
		fmt.Printf("[!] %v\n", err)
		faults++
	case due:
		fmt.Printf("[ ] An earlier version has stored something here; 'wallfacer run' converts it\n")
	}
	return faults
}

// checkAccounts says of each account whether agents can use its models. Only the one that they
// use when nobody chooses has to be ready.
func checkAccounts(at backup.Place) (faults int) {
	settings, _ := envconfig.Parse(at.EnvFile) // one that cannot be read is named by checkFiles
	values, _ := envconfig.ReadRaw(at.EnvFile)
	computer := settings.Computer()
	computer.Hosted = edge.Hosted(at.Config, at.EnvFile)
	for _, p := range harness.Providers() {
		mark, needed := "[ ]", p.Account == computer.Account()
		if needed {
			mark = "[!]"
		}
		on, err := computer.For(harness.Choice{Model: string(p.Account)}, harness.Need{Works: true})
		if err == nil {
			err = sayProgram(mark, p, on, computer.Binaries)
		} else {
			sayWhatIsMissing(mark, p, err)
		}
		if err != nil && needed {
			fmt.Printf("    One account is enough. Without a choice, agents use the first one that is ready.\n")
			faults++
		}
		saySettings(p.Account, values)
	}
	fmt.Println()
	fmt.Printf("Model for work:          %s\n", cmp.Or(computer.Default, "that of the first account that is ready"))
	fmt.Printf("Model for reviews:       %s\n", cmp.Or(settings.ReviewModel, "default"))
	fmt.Printf("Model for small things:  %s\n", cmp.Or(settings.SmallModel, computer.Small(), "that for work"))
	return faults
}

// sayProgram names the program that runs the models of an account, and asks it for its
// version. The error is that it does not start.
func sayProgram(mark string, p harness.Provider, on harness.Pick, places harness.Binaries) error {
	id := on.Harness
	h, _ := harness.Lookup(id)
	path, err := places.Find(id)
	if err != nil {
		return err // it was there a moment ago
	}
	if _, hosted := harness.LevelOf(on.Model); hosted && id == harness.BuiltIn() {
		fmt.Printf("[ok] %s, with the agent of latere.ai\n", p.Label)
		return nil
	}
	if id == harness.BuiltIn() {
		fmt.Printf("[ok] %s, with %s, which is a part of Wallfacer\n", p.Label, h.Program().Name)
		return nil
	}
	name := p.Label
	if program := h.Program().Name; program != name {
		name += ", with " + program
	}
	version, err := cliVersion(path)
	if err != nil {
		fmt.Printf("%s %s: %s\n", mark, name, path)
		fmt.Printf("    It does not say its version: %v\n", err)
		return err
	}
	fmt.Printf("[ok] %s: %s\n", name, path)
	fmt.Printf("     %s\n", strings.TrimSpace(version))
	return nil
}

func sayWhatIsMissing(mark string, p harness.Provider, err error) {
	missing, ok := errors.AsType[*harness.NotInstalledError](err)
	if !ok {
		fmt.Printf("%s %v\n", mark, err)
		return
	}
	fmt.Printf("%s %s cannot be used yet: %v\n", mark, p.Label, missing)
	fmt.Printf("    Install %s: %s\n", missing.Program.Name, cmp.Or(missing.Program.Install, missing.Program.Page))
}

// settingsOf names what the env file can have for an account. Those of others belong to their
// own programs.
var settingsOf = map[account.ID][]string{
	account.Latere: {"LATERE_API_KEY", "LATERE_BASE_URL"},
	account.Claude: {"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "CLAUDE_DEFAULT_MODEL"},
	account.OpenAI: {"OPENAI_API_KEY", "OPENAI_BASE_URL", "CODEX_DEFAULT_MODEL"},
	account.Grok:   {"XAI_API_KEY"},
}

// saySettings shows those of an account that are set, with the secrets masked.
func saySettings(a account.ID, values map[string]string) {
	for _, name := range settingsOf[a] {
		value := values[name]
		if strings.HasSuffix(name, "_KEY") || strings.HasSuffix(name, "_TOKEN") {
			value = envconfig.MaskToken(value)
		}
		if value != "" {
			fmt.Printf("     %s = %s\n", name, value)
		}
	}
}

func checkGit() (faults int) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		fmt.Printf("[!] Git not found\n")
		fmt.Printf("    Git is needed for worktrees, diffs, and auto-push.\n")
		return 1
	}
	version, _ := cmdexec.New(gitPath, "--version").Output()
	fmt.Printf("[ok] %s\n", version)
	return 0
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
