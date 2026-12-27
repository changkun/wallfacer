// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/coordinator"
	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/server"
	"latere.ai/x/wallfacer/internal/server/servertest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// TestRulesOfTheTeam has an owner write a rule while the computer of a member runs. It holds
// there at once, after a restart without the server, and until the computer has left.
func TestRulesOfTheTeam(t *testing.T) {
	team, ada := servertest.New(t)
	host := testrepo.New(t, "a.md", "A")
	his, folder := inTeam(t, team, team.Add("Bob"), host)
	push, err := json.Marshal(map[string]string{"workspace": folder}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	refused := func() bool {
		t.Helper()
		answer := his.send(http.MethodPost, "/api/o/local/w/app/git/push", string(push)).Body.String()
		// What no rule is against gets as far as git, which has nowhere to push to.
		if !strings.Contains(answer, `"rule_land"`) && !strings.Contains(answer, `"git_push_failed"`) {
			t.Fatalf("a push is answered %s", answer)
		}
		return strings.Contains(answer, `"rule_land"`)
	}
	soon := func(is func() bool) {
		t.Helper()
		waittest.For(t, 15*time.Second, is)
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
		change := server.RulesChange{Number: page().Number, Rules: rules.Rules{Repositories: []string{coordinator.RepoKey(folder)}, Land: land}}
		if code := ada.Ask(http.MethodPut, "/rules", change, nil); code != http.StatusNoContent {
			t.Fatalf("the rules are answered %d", code)
		}
	}
	current := func() bool { c := page().Computers; return len(c) == 1 && c[0].Current && c[0].Version == "dev" }
	soon(current) // it has asked
	if refused() {
		t.Fatal("the button to push is refused without a rule")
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
	if err := his.kept().Delete(); err != nil {
		t.Fatal(err)
	}
	if refused() {
		t.Error("the rule holds on a computer that has left the server")
	}
	soon(func() bool { _, err := os.Stat(filepath.Join(his.configDir, "rules.json")); return os.IsNotExist(err) })
}

// TestRules_AreNotAskedForWhileTheServerIsOff sends nothing for a person who has switched off
// that anything goes there. What holds goes on to hold.
func TestRules_AreNotAskedForWhileTheServerIsOff(t *testing.T) {
	team, ada := servertest.New(t)
	hers, folder := inTeam(t, team, ada, testrepo.New(t, "a.md", "A"))
	gate := &coordinationGate{servers: commentServers{joined: &joinedServer{kept: hers.kept()}}}
	k := &ruleKeeper{gate: gate, book: openMembership(t.TempDir(), filepath.Join(hers.configDir, ".env")).rules, version: "v1"}
	change := server.RulesChange{Rules: rules.Rules{Repositories: []string{coordinator.RepoKey(folder)}, Land: rules.ByPull}}
	if code := ada.Ask(http.MethodPut, "/rules", change, nil); code != http.StatusNoContent {
		t.Fatalf("the rules are answered %d", code)
	}
	asks := func(opted, want bool) {
		t.Helper()
		gate.optedIn.Store(opted)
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
	gate.optedIn.Store(true)
	ruled, heard := make(bell, 1), make(chan rules.Land, 10)
	k.changed = func(context.Context) { heard <- k.book.Of(folder).Land }
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() { defer close(ended); k.follow(ruled)(ctx) }()
	ruled.ring()
	change = server.RulesChange{Number: 1, Rules: rules.Rules{Repositories: change.Rules.Repositories, Land: rules.ByMerger}}
	waittest.For(t, 10*time.Second, func() bool { return len(ruled) == 0 })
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
	waittest.For(t, 10*time.Second, func() bool { return len(ruled) == 0 })
	stop()
	<-ended
	if len(heard) > 0 {
		t.Error("something is called a change that is none")
	}
}

// TestRules_ANewMonth is told although the server is off: a task that waits because the month
// was spent goes on.
func TestRules_ANewMonth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { // whose clock stands at the first of January 2000
		joined := &joinedServer{kept: joining.In(filepath.Join(t.TempDir(), ".env"))}
		if err := joined.kept.Save(joining.Membership{}, "t"); err != nil {
			t.Fatal(err)
		}
		k := &ruleKeeper{gate: &coordinationGate{servers: commentServers{joined: joined}}, version: "v1"}
		var err error
		if k.book, err = rules.Open(t.TempDir(), func() string { return "c1" }); err != nil {
			t.Fatal(err)
		}
		var told []time.Time
		k.changed = func(context.Context) { told = append(told, time.Now().UTC()) }
		ctx, stop := context.WithCancel(t.Context())
		go k.follow(nil)(ctx)
		time.Sleep(45 * 24 * time.Hour)
		synctest.Wait()
		stop()
		synctest.Wait()
		if len(told) != 1 || rules.Month(told[0]) != "2000-02" || told[0].Day() != 1 || told[0].Hour() != 0 {
			t.Errorf("a new month is told at %v", told)
		}
	})
}

func TestOpenMembership_WithABrokenFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "rules.json"), "{")
	m := openMembership(dir, filepath.Join(dir, ".env"))
	if n := m.rules.Given().Number; n != 0 {
		t.Errorf("a broken file has the rules number %d", n)
	}
}
