// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/migrate"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/workspace"
)

func TestSettingsHaveTheirPresentNames(t *testing.T) {
	const signedIn = "ANTHROPIC_API_KEY=sk-1\n"
	for name, c := range map[string]struct {
		was                    string
		model, reviews, smallM string
	}{
		"nothing chosen":                {"WALLFACER_AUTO_PUSH=false\nWALLFACER_AUTO_PUSH_THRESHOLD=3\n", "", "", ""},
		"a program for all":             {"WALLFACER_DEFAULT_SANDBOX=codex\n", "openai", "", ""},
		"one for the work":              {"WALLFACER_DEFAULT_SANDBOX=codex\nWALLFACER_SANDBOX_IMPLEMENTATION=Claude\n", "claude", "", ""},
		"one for tests":                 {"WALLFACER_SANDBOX_TESTING=cursor\n", "", "cursor", ""},
		"a model for tests":             {"WALLFACER_TEST_MODEL=gpt-5\nWALLFACER_SANDBOX_TESTING=cursor\n", "", "gpt-5", ""},
		"numbers for tests and reviews": {"WALLFACER_MAX_TEST_PARALLEL=4\nWALLFACER_REVIEW_FORKS=2\n", "", "", ""},
		"one for titles":                {"WALLFACER_SANDBOX_TITLE=codex\nWALLFACER_SANDBOX_OVERSIGHT=claude\n", "", "", "openai"},
		"one for titles and its model":  {"WALLFACER_SANDBOX_COMMIT_MESSAGE=codex\nCODEX_TITLE_MODEL=mine\n", "", "", "openai/mine"},
		"a model for titles":            {signedIn + "CLAUDE_TITLE_MODEL=claude-haiku-4-5\nCODEX_TITLE_MODEL=gpt-5-mini\n", "", "", "claude-haiku-4-5"},
		"one of another account":        {signedIn + "CODEX_TITLE_MODEL=gpt-5-mini\n", "", "", ""},
		"a program that is gone":        {"WALLFACER_DEFAULT_SANDBOX=gemini\n", "", "", ""},
		"summaries while a task runs":   {"WALLFACER_OVERSIGHT_INTERVAL=5\n", "", "", ""},
		"a choice of today": {
			"WALLFACER_MODEL=opus\nWALLFACER_REVIEW_MODEL=sonnet\nWALLFACER_SMALL_MODEL=haiku\nWALLFACER_DEFAULT_SANDBOX=codex\nWALLFACER_SANDBOX_TESTING=codex\nWALLFACER_SANDBOX_TITLE=codex\n",
			"opus", "sonnet", "haiku",
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := homeWith(t, map[string]string{".env": "# mine\n" + c.was}).migrated()
			is, err := envconfig.Parse(h.EnvFile)
			h.must(err)
			if is.Model != c.model || is.ReviewModel != c.reviews || is.SmallModel != c.smallM {
				t.Errorf("models = %q, %q, %q, want %q, %q, %q", is.Model, is.ReviewModel, is.SmallModel, c.model, c.reviews, c.smallM)
			}
			file := h.read(".env")
			if !strings.HasPrefix(file, "# mine\n") || strings.Contains(c.was, signedIn) != strings.Contains(file, signedIn) {
				t.Errorf("the rest of the file has changed:\n%s", file)
			}
			for _, old := range []string{"SANDBOX", "TITLE_MODEL", "AUTO_PUSH", "OVERSIGHT_INTERVAL", "TEST_MODEL", "MAX_TEST", "REVIEW_FORKS"} {
				if strings.Contains(file, old) {
					t.Errorf("%s is still in the file:\n%s", old, file)
				}
			}
			if due, err := migrate.Due(h.Place); err != nil || due {
				t.Errorf("due = %v, %v after the settings were converted", due, err)
			}
		})
	}
}

// A template of the first version had a word in the place of the token. It says that somebody
// is signed in who is not.
func TestAWordInThePlaceOfAToken(t *testing.T) {
	const word = "export CLAUDE_CODE_OAUTH_TOKEN='your-oauth-token-here' # from claude setup-token\n"
	for was, want := range map[string]string{
		word:                                    "",
		word + "CLAUDE_CODE_OAUTH_TOKEN=real\n": "real",
		"CLAUDE_CODE_OAUTH_TOKEN=real\n" + word: "real",
	} {
		h := homeWith(t, map[string]string{".env": was + "# mine\n"}).migrated()
		if is, err := envconfig.Parse(h.EnvFile); err != nil || is.OAuthToken != want || !strings.Contains(h.read(".env"), "# mine\n") {
			t.Errorf("%q has become %q, %v, want the token %q", was, h.read(".env"), err, want)
		}
	}
}

// The access token of a sign-in with OpenAI was kept as an API key, which it is not.
func TestAnAccessTokenInThePlaceOfAKey(t *testing.T) {
	const token = "OPENAI_API_KEY=eyJhbGciOiJub25lIn0.eyJleHAiOjF9.c2ln\n"
	for was, want := range map[string]string{
		token:                              "",
		token + "OPENAI_API_KEY=sk-real\n": "sk-real",
		"OPENAI_API_KEY=sk-real\n":         "sk-real",
		token + "OPENAI_BASE_URL=https://ai.example.com/v1\n": "eyJhbGciOiJub25lIn0.eyJleHAiOjF9.c2ln",
	} {
		h := homeWith(t, map[string]string{".env": was}).migrated()
		is, err := envconfig.Parse(h.EnvFile)
		h.must(err)
		if is.OpenAIAPIKey != want {
			t.Errorf("the key of %q is %q, want %q", was, is.OpenAIAPIKey, want)
		}
	}
}

// Whoever keeps the keys in the keyring of the computer has the same token there. No file gets
// it, because that is what they have chosen.
func TestAnAccessTokenInTheKeyring(t *testing.T) {
	const token, others = "eyJhbGciOiJub25lIn0.eyJleHAiOjF9.c2ln", "CURSOR_API_KEY=mine\n"
	for was, want := range map[string]envconfig.Config{
		"OPENAI_API_KEY=" + token + "\n": {},
		"OPENAI_API_KEY=sk-real\n":       {OpenAIAPIKey: "sk-real"},
		"OPENAI_API_KEY=" + token + "\nOPENAI_BASE_URL=https://ai.example.com/v1\n": {OpenAIAPIKey: token},
		"CLAUDE_CODE_OAUTH_TOKEN=your-oauth-token-here\n":                           {},
		"CLAUDE_CODE_OAUTH_TOKEN=real\n":                                            {OAuthToken: "real"},
	} {
		keyring.MockInit()
		h := homeWith(t, map[string]string{".env": others + was})
		h.must(envconfig.Set(h.EnvFile, map[string]string{"WALLFACER_SECRET_STORE": "keyring"}))
		h.migrated()
		is, err := envconfig.Parse(h.EnvFile)
		h.must(err)
		if is.SecretStore != "keyring" || is.OpenAIAPIKey != want.OpenAIAPIKey || is.OAuthToken != want.OAuthToken || is.CursorAPIKey != "mine" {
			t.Errorf("%q has become the keys %q, %q and %q in the %s", was, is.OpenAIAPIKey, is.OAuthToken, is.CursorAPIKey, is.SecretStore)
		}
		for name, content := range h.all(true) {
			if strings.Contains(content, token) {
				t.Errorf("%s has the token that was in the keyring:\n%s", name, content)
			}
		}
		if due, err := migrate.Due(h.Place); err != nil || due {
			t.Errorf("due = %v, %v after the keyring was cleaned", due, err)
		}
	}
}

// The person can unlock it later, and has the rest of Wallfacer meanwhile.
func TestALockedKeyringDoesNotKeepTheStart(t *testing.T) {
	keyring.MockInit()
	h := homeWith(t, map[string]string{".env": "OPENAI_API_KEY=sk-real\n"})
	h.must(envconfig.Set(h.EnvFile, map[string]string{"WALLFACER_SECRET_STORE": "keyring"}))
	was := h.read(".env")
	keyring.MockInitWithError(errors.New("locked"))
	if is := h.migrated().read(".env"); is != was {
		t.Errorf("the settings were\n%s\nand are\n%s", was, is)
	}
}

func TestDaysOfTheCostsOfChats(t *testing.T) {
	for was, want := range map[string]int{
		"WALLFACER_PLANNING_WINDOW_DAYS=7\n":                                        7,
		"WALLFACER_PLANNING_WINDOW_DAYS=7\nWALLFACER_AGENT_SESSION_WINDOW_DAYS=0\n": 0,
	} {
		h := homeWith(t, map[string]string{".env": was}).migrated()
		if is, err := envconfig.Parse(h.EnvFile); err != nil || is.AgentSessionWindowDays != want {
			t.Errorf("%q became %d, %v, want %d", was, is.AgentSessionWindowDays, err, want)
		}
	}
}

// The switch for all workspaces is a choice of each one that had none.
func TestPushIsAChoiceOfEachWorkspace(t *testing.T) {
	h := homeWith(t, map[string]string{
		".env": "WALLFACER_AUTO_PUSH=true\n",
		"workspaces.json": `[{"id":"w1","folders":["/a"],"data_key":"k1"},
			{"id":"w2","folders":["/b"],"data_key":"k2","shipping":{"land":"here","check":"","release":"none","command":""}}]`,
	}).migrated()
	all, err := workspace.LoadGroups(h.Config)
	if err != nil || len(all) != 2 || all[0].Shipping.Land != shipchoice.LandPush || all[1].Shipping.Land != shipchoice.LandHere {
		t.Errorf("workspaces = %+v, %v", all, err)
	}
	homeWith(t, map[string]string{".env": "WALLFACER_AUTO_PUSH=true\n"}).migrated() // without any workspace
}

const oneServer = `{"server":"https://team.example","id":"c1","computer":"laptop","person":"Ada","organization":"Acme","organization_id":"o1"}`

// Version 0.8 knew one server, whose token has a name of its own.
func TestTheOnlyServerIsInAList(t *testing.T) {
	h := homeWith(t, map[string]string{".env": "", "server.json": oneServer})
	h.must(migrate.Organizations(h.Place))
	joined, err := client.In(h.EnvFile).Memberships()
	if err != nil || len(joined) != 1 || joined[0].Secret != "server" || joined[0].Server != "https://team.example" || joined[0].Organization != "Acme" {
		t.Fatalf("organizations = %+v, %v", joined, err)
	}
	if joined[0].Account != (joining.Account{ID: "c1", Computer: "laptop", Person: "Ada", Organization: "Acme", OrganizationID: "o1"}) {
		t.Errorf("account = %+v", joined[0].Account)
	}
	if h.has("format.json") || h.has("data") {
		t.Error("more than the organizations was converted")
	}
	h.must(migrate.Organizations(h.Place))
	h.before()
}

func TestAnUnreadableServerFileStays(t *testing.T) {
	h := homeWith(t, map[string]string{".env": "", "server.json": "{"}).migrated()
	if h.read("server.json") != "{" {
		t.Error("the file has changed")
	}
}

func TestOrganizationsOfAFolderInUse(t *testing.T) {
	h := homeWith(t, map[string]string{".env": "", "server.json": oneServer})
	lock, err := folderlock.Use(h.Config)
	h.must(err)
	defer lock.Close()
	if err := migrate.Organizations(h.Place); !errors.Is(err, migrate.ErrInUse) {
		t.Errorf("while an earlier version runs: %v", err)
	}
}

// A setting that is read as another one is worse than a server that does not start.
func TestAnUnreadableEnvFileEndsTheStart(t *testing.T) {
	h := homeWith(t, nil)
	h.must(os.Mkdir(h.EnvFile, 0o755))
	if err := migrate.Run(h.Place); err == nil {
		t.Error("the server starts without its settings")
	}
	h = homeWith(t, map[string]string{".env": ""})
	h.must(os.Mkdir(h.path("server.json"), 0o755))
	if err := migrate.Run(h.Place); err == nil {
		t.Error("the server starts without its organizations")
	}
}
