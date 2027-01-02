// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/coordinator"
	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/server"
	"latere.ai/x/wallfacer/internal/server/servertest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// TestRulesOfTheTeam has an owner write a rule while the computer of a member runs. It holds
// there at once, after a restart without the server, and until the computer has left.
func TestRulesOfTheTeam(t *testing.T) {
	team, ada := servertest.New(t)
	host := testrepo.New(t, "a.md", "A")
	his, folder := inTeam(t, team, team.Add("Bob"), host)
	testrepo.Configure(t, folder, "branch.main.remote", "origin", "branch.main.merge", "refs/heads/main")
	for _, args := range [][]string{{"fetch", "-q"}, {"reset", "-q", "--hard", "origin/main"}} {
		if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", folder}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	testrepo.Commit(t, folder, "only here")
	sync, err := json.Marshal(map[string]string{"workspace": folder}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	refused := func() bool {
		t.Helper()
		answer := his.send(http.MethodPost, "/api/o/local/w/app/git/sync", string(sync)).Body.String()
		// What no rule is against gets as far as git, which does not push to a branch that is
		// checked out.
		if !strings.Contains(answer, `"rule_land"`) && !strings.Contains(answer, `"git_push_failed"`) {
			t.Fatalf("a sync is answered %s", answer)
		}
		return strings.Contains(answer, `"rule_land"`)
	}
	soon := func(is func() bool) {
		t.Helper()
		testwait.For(t, is)
	}
	page := func() (p server.OrganizationRules) {
		t.Helper()
		if code := ada.Ask(http.MethodGet, "/rules", nil, &p); code != http.StatusOK {
			t.Fatalf("the page of the rules answers %d", code)
		}
		return p
	}
	says := func(land rules.Land) {
		t.Helper()
		change := server.RulesChange{Number: page().Number, Rules: rules.Rules{Repositories: []string{coordinator.RepoKey(computer.New().Repository(folder))}, Land: land}}
		if code := ada.Ask(http.MethodPut, "/rules", change, nil); code != http.StatusNoContent {
			t.Fatalf("the rules are answered %d", code)
		}
	}
	current := func() bool { c := page().Computers; return len(c) == 1 && c[0].Current && c[0].Version == "dev" }
	soon(current) // it has asked
	if refused() {
		t.Fatal("the push of a sync is refused without a rule")
	}
	says(rules.ByPull)
	soon(refused)
	soon(current)

	his.sc.Shutdown()
	team.Down(true)
	his.start()
	if !refused() {
		t.Error("the rule does not hold after a restart without the server")
	}
	his.sc.Shutdown()
	team.Down(false)
	his.start()
	says("")
	soon(func() bool { return !refused() })

	says(rules.ByPull)
	soon(refused)
	leave(t, his.kept())
	soon(func() bool { return !refused() })
	soon(func() bool {
		text, err := os.ReadFile(filepath.Join(his.configDir, "rules.json"))
		return err == nil && !strings.Contains(string(text), string(rules.ByPull))
	})
}

// TestRules_AreNotAskedForWhileTheServerIsOff sends nothing for a person who has switched off
// that anything goes there. What holds goes on to hold.
func TestRules_AreNotAskedForWhileTheServerIsOff(t *testing.T) {
	team, ada := servertest.New(t)
	hers, folder := inTeam(t, team, ada, testrepo.New(t, "a.md", "A"))
	joined := openOrganizations(t.TempDir(), filepath.Join(hers.configDir, ".env"), nil, computer.New())
	m := (*joined.members.Load())[0]
	token := heldToken{kept: joined.kept, of: m}
	var on bool
	k := &ruleKeeper{at: func() (joining.Server, string, bool) { return m.Server, token.value(), on }, computer: m.ID, book: joined.rules, version: "v1"}
	change := server.RulesChange{Rules: rules.Rules{Repositories: []string{coordinator.RepoKey(computer.New().Repository(folder))}, Land: rules.ByPull}}
	if code := ada.Ask(http.MethodPut, "/rules", change, nil); code != http.StatusNoContent {
		t.Fatalf("the rules are answered %d", code)
	}
	asks := func(opted, want bool) {
		t.Helper()
		on = opted
		if changed, err := k.ask(t.Context()); changed != want || err != nil {
			t.Errorf("with %v the rules have changed: %v, %v", opted, changed, err)
		}
	}
	asks(false, false)
	asks(true, true)
	asks(false, false)
	if k.book.Of(folder).Land != rules.ByPull {
		t.Error("the rules are gone while the server is off")
	}

	// What waits here for other rules hears of a change, and of nothing else.
	on = true
	ruled, heard := make(bell, 1), make(chan rules.Land, 10)
	k.changed = func() { heard <- k.book.Of(folder).Land }
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() { defer close(ended); k.follow(ctx, ruled) }()
	ruled.ring()
	change = server.RulesChange{Number: 1, Rules: rules.Rules{Repositories: change.Rules.Repositories, Land: rules.ByMerger}}
	testwait.For(t, func() bool { return len(ruled) == 0 })
	if code := ada.Ask(http.MethodPut, "/rules", change, nil); code != http.StatusNoContent {
		t.Fatalf("the rules are answered %d", code)
	}
	ruled.ring()
	select {
	case got := <-heard:
		if got != rules.ByMerger {
			t.Errorf("with the change %q holds", got)
		}
	case <-time.After(10 * time.Second):
		t.Error("nobody hears of the change")
	}
	ruled.ring()
	testwait.For(t, func() bool { return len(ruled) == 0 })
	stop()
	<-ended
	if len(heard) > 0 {
		t.Error("something is called a change that is none")
	}
}

func TestOpenOrganizations_WithABrokenFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "rules.json"), "{")
	if n := openOrganizations(dir, filepath.Join(dir, ".env"), nil, computer.New()).rules.Given("").Number; n != 0 {
		t.Errorf("a broken file has the rules number %d", n)
	}
}
