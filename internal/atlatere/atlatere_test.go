// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package atlatere_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/atlatere"
	"latere.ai/x/wallfacer/internal/atlatere/atlateretest"
	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }

// computer is a home with a folder for the worktrees, and the variables of whoever works in it.
type computer struct {
	t         *testing.T
	worktrees string
	variables map[string]string
	service   *lateretest.Service
}

func someComputer(t *testing.T) *computer {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(name, home)
	}
	c := &computer{t: t, worktrees: filepath.Join(home, ".latere", "worktrees"), service: lateretest.NewService(t)}
	c.variables = map[string]string{
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"), "XDG_STATE_HOME": filepath.Join(home, ".local", "state"), "AUTH_URL": c.service.URL,
	}
	if err := os.MkdirAll(c.worktrees, 0o700); err != nil {
		t.Fatal(err)
	}
	return c
}

func (c *computer) signIn() {
	c.service.SaveSignIn(filepath.Join(c.variables["XDG_CONFIG_HOME"], "latere", "auth-token.json"), "latere-cli")
}

func (c *computer) agent() harness.Hosted {
	c.t.Helper()
	return atlatere.Agent(atlatere.Check(c.t.Context(), func(name string) string { return c.variables[name] }, c.worktrees))
}

func TestTheAgentWorksWhereThePersonHasLetIt(t *testing.T) {
	c := someComputer(t)
	connection := atlateretest.Connect(t, filepath.Dir(c.worktrees))
	c.variables["XDG_STATE_HOME"] = connection.State
	if got := c.agent(); got != (harness.Hosted{}) {
		t.Errorf("nobody is signed in, and the agent is %+v", got)
	}
	c.signIn()
	if got := c.agent(); !got.Ready {
		t.Errorf("the folder is shared, and the agent is %+v", got)
	}

	for name, tc := range map[string]struct {
		folders []atlateretest.Folder
		want    harness.Hosted
	}{
		"below the home folder": {[]atlateretest.Folder{{Path: "~/.latere/worktrees", Write: true}}, harness.Hosted{Ready: true}},
		"to read, and in another one to change": {
			[]atlateretest.Folder{{Path: c.worktrees}, {Path: filepath.Dir(c.worktrees), Write: true}}, harness.Hosted{Ready: true},
		},
		"only to read": {[]atlateretest.Folder{{Path: c.worktrees}}, harness.Hosted{
			Missing: "The agent of latere.ai can only read ~/.latere/worktrees. Set write to true for it in ~/.config/latere/device.yaml, then run latere devices connect again.",
		}},
		"others only, one of them gone": {[]atlateretest.Folder{{Path: "~/gone", Write: true}, {Path: t.TempDir(), Write: true}}, harness.Hosted{
			Missing: "The folder ~/.latere/worktrees is not shared with latere.ai. Add it to folders in ~/.config/latere/device.yaml, then run latere devices connect again.",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			connection.Share(tc.folders...)
			if got := c.agent(); got != tc.want {
				t.Errorf("the agent is %+v, want %+v", got, tc.want)
			}
		})
	}

	for state, want := range map[string]harness.Hosted{
		"paused":        {Missing: "The connection of this computer to latere.ai is paused.", Command: "latere devices resume"},
		"offline":       {Missing: "This computer cannot reach latere.ai at the moment."},
		"starting":      {Missing: "This computer cannot reach latere.ai at the moment."},
		"not_connected": {Missing: "This computer is not connected to latere.ai. Connect it in Latere Studio."},
	} {
		t.Run(state, func(t *testing.T) {
			connection.Is(state)
			if got := c.agent(); got != want {
				t.Errorf("the agent is %+v, want %+v", got, want)
			}
		})
	}
}

// Whoever is signed in is told what connects the computer, and with Windows that nothing does. One
// that was connected before has its folders in a file.
func TestAComputerThatIsNotConnected(t *testing.T) {
	c := someComputer(t)
	c.signIn()
	missing := atlateretest.NotConnected()
	if runtime.GOOS == "windows" {
		if got, want := c.agent(), (harness.Hosted{Missing: missing}); got != want {
			t.Errorf("the agent is %+v, want %+v", got, want)
		}
		return
	}
	if got, want := c.agent(), (harness.Hosted{Missing: missing, Command: "latere devices connect --folder ~/.latere/worktrees"}); got != want {
		t.Errorf("the agent is %+v, want %+v", got, want)
	}
	c.worktrees = filepath.Join(filepath.Dir(c.worktrees), "it's a folder")
	if got, want := c.agent().Command, `latere devices connect --folder ~/'.latere/it'\''s a folder'`; got != want {
		t.Errorf("the command is %s, want %s", got, want)
	}
	policy := filepath.Join(c.variables["XDG_CONFIG_HOME"], "latere", "device.yaml")
	if err := os.WriteFile(policy, []byte("folders: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, want := c.agent(), (harness.Hosted{Missing: missing, Command: "latere devices connect"}); got != want {
		t.Errorf("the agent is %+v, want %+v", got, want)
	}
}

// Only a personal account has the computers of the person.
func TestASignInForAnOrganization(t *testing.T) {
	c := someComputer(t)
	c.service.SignInFor("org-1")
	c.signIn()
	want := harness.Hosted{Missing: "The agent of latere.ai works for a personal account only. Sign out of the organization, then sign in again."}
	if got := c.agent(); got != want {
		t.Errorf("the agent is %+v, want %+v", got, want)
	}
}

// Hardly anybody sets the variables for the folders of programs. The sign-in, the connection and
// what is shared are then below the home folder.
func TestTheUsualFolders(t *testing.T) {
	c := someComputer(t)
	home := c.connectAtHome(t)
	c.variables = map[string]string{"AUTH_URL": c.service.URL}
	if got := c.agent(); !got.Ready {
		t.Errorf("the agent is %+v", got)
	}
	c.worktrees = filepath.Join(home, "elsewhere")
	want := harness.Hosted{Missing: "The folder ~/elsewhere is not shared with latere.ai. Add it to folders in ~/.config/latere/device.yaml, then run latere devices connect again."}
	if got := c.agent(); got != want {
		t.Errorf("the agent is %+v, want %+v", got, want)
	}
}

// connectAtHome makes a home of this computer that has a sign-in and a connection where they are
// without a variable, and shares the folder for the worktrees.
func (c *computer) connectAtHome(t *testing.T) (home string) {
	t.Helper()
	connection := atlateretest.Connect(t)
	home = connection.State
	for _, name := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(name, home)
	}
	c.variables["XDG_CONFIG_HOME"] = filepath.Join(home, ".config")
	c.signIn()
	if err := os.Mkdir(filepath.Join(home, ".local"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(home, filepath.Join(home, ".local", "state")); err != nil {
		t.Fatal(err)
	}
	connection.Share(atlateretest.Folder{Path: c.worktrees, Write: true})
	return home
}

// Nothing can be told to the person when it is not known what is shared, or where that would be
// known: the agent is no choice then, and the log says why.
func TestWhatIsSharedIsNotKnown(t *testing.T) {
	c := someComputer(t)
	connection := atlateretest.Connect(t, c.worktrees)
	c.variables["XDG_STATE_HOME"] = connection.State
	c.signIn()
	connection.KeepFolders()
	if got := c.agent(); got != (harness.Hosted{}) {
		t.Errorf("the program does not say what is shared, and the agent is %+v", got)
	}
	delete(c.variables, "XDG_STATE_HOME")
	for _, name := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(name, "")
	}
	if got := c.agent(); got != (harness.Hosted{}) {
		t.Errorf("there is no home folder, and the agent is %+v", got)
	}
}

// An agent that starts together with its server waits until that has connected the computer. It
// does not wait for what nobody does.
func TestAnAgentWaitsForTheConnection(t *testing.T) {
	c := someComputer(t)
	lookup := func(name string) string { return c.variables[name] }
	reached := func(ctx context.Context) error {
		_, err := atlatere.Reached(ctx, lookup, c.worktrees)
		return err
	}
	if err := reached(t.Context()); err == nil || !strings.HasPrefix(err.Error(), atlateretest.NotConnected()) {
		t.Errorf("nobody connects the computer, and the error is %v", err)
	}
	connection := atlateretest.Connect(t, c.worktrees)
	c.variables[atlatere.KeptBy] = "true"
	ctx, end := context.WithCancel(t.Context())
	end()
	if err := reached(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("the agent has ended, and the error is %v", err)
	}
	c.variables["XDG_STATE_HOME"] = connection.State
	connection.Is("starting")
	asked := connection.Asked()
	done := make(chan error)
	go func() { done <- reached(t.Context()) }()
	testwait.For(t, func() bool { return connection.Asked() > asked })
	connection.Is("online")
	if err := <-done; err != nil {
		t.Errorf("the computer is connected, and the error is %v", err)
	}
}
