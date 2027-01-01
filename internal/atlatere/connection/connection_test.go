// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package connection_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"latere.ai/x/wallfacer/internal/atlatere"
	"latere.ai/x/wallfacer/internal/atlatere/atlateretest"
	"latere.ai/x/wallfacer/internal/atlatere/connection"
	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func TestMain(m *testing.M) {
	atlateretest.RunAsProgram()
	os.Exit(testenv.RunIsolated(m))
}

// someone has a computer with the command of Latere, and a server on it.
type someone struct {
	*connection.Keeper
	t       *testing.T
	command *atlateretest.Program
	signIn  string // the file
	folder  string // with the working copies
	running string
}

func signedIn(t *testing.T) *someone {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	// None of these is for the command.
	t.Setenv("OPENAI_API_KEY", "sk-1")
	t.Setenv("WALLFACER_MODEL", "latere")
	s := &someone{t: t, command: atlateretest.Install(t, t.Setenv), folder: filepath.Join(home, "worktrees"), running: filepath.Join(home, "processes")}
	s.signIn = filepath.Join(home, ".config", "latere", "auth-token.json")
	if err := os.Mkdir(s.folder, 0o700); err != nil {
		t.Fatal(err)
	}
	service := lateretest.NewService(t)
	t.Setenv("AUTH_URL", service.URL)
	service.SaveSignIn(s.signIn, "latere-cli")
	s.restart()
	return s
}

// restart is another server on the same computer.
func (s *someone) restart() {
	s.Keeper = connection.New(connection.Place{Lookup: os.Getenv, Folder: s.folder, Remember: func(name string, pid int) (func() error, error) {
		record, err := executor.Remember(s.running, name, pid)
		return record.End, err
	}})
	s.t.Cleanup(s.Stop)
}

func (s *someone) connects() {
	s.t.Helper()
	terms, err := s.Connect(s.t.Context(), "")
	if err != nil || terms == nil {
		s.t.Fatalf("Connect = %+v, %v, want terms", terms, err)
	}
	if terms, err = s.Connect(s.t.Context(), terms.Consent); err != nil || terms != nil {
		s.t.Fatalf("with the consent, Connect = %+v, %v", terms, err)
	}
}

func (s *someone) agentIs(want harness.Hosted) {
	s.t.Helper()
	if got := s.Agent(s.t.Context()); got != want {
		s.t.Errorf("the agent is %+v, want %+v", got, want)
	}
}

func (s *someone) agentBecomes(want harness.Hosted) {
	s.t.Helper()
	testwait.For(s.t, func() bool { return s.Agent(s.t.Context()) == want })
}

var (
	kept = harness.Hosted{Ready: true, Connection: harness.ConnectionKept}
	off  = harness.Hosted{Missing: "The agent of latere.ai cannot use this computer yet. Connect it in Settings › Models.", Connection: harness.NotConnected}
)

// Nothing is connected before the person has seen what that allows, and nothing runs then.
func TestThePersonAgreesFirst(t *testing.T) {
	s := signedIn(t)
	s.agentIs(off)
	terms, err := s.Connect(t.Context(), "")
	if err != nil || terms == nil || len(terms.Facts) != 5 || terms.Facts[0].Text != atlateretest.Folders || terms.Facts[0].Items[0] != s.folder+" (read-write)" || terms.Facts[2].Note == "" {
		t.Fatalf("Connect = %+v, %v", terms, err)
	}
	if other, err := s.Connect(t.Context(), "of other terms"); err != nil || other == nil || other.Consent != terms.Consent {
		t.Errorf("with the consent to others, Connect = %+v, %v", other, err)
	}
	if s.command.Runs() || s.command.Shared() != nil {
		t.Errorf("nobody has agreed, and the command runs: %v, shared is %v", s.command.Runs(), s.command.Shared())
	}
	s.agentIs(off)

	s.connects()
	s.agentIs(kept)
	if got := s.command.Shared(); len(got) != 1 || got[0] != (atlateretest.Folder{Path: s.folder, Write: true}) {
		t.Errorf("shared is %v", got)
	}
	s.Stop()
	if s.command.Runs() {
		t.Error("the command runs after its server has ended")
	}
	s.agentIs(off)
}

// The person is asked once. A server connects the computer again when it starts, and when the
// command has ended.
func TestAConnectionThatIsKept(t *testing.T) {
	s := signedIn(t)
	s.connects()
	s.Stop()
	s.restart()
	s.Keep()
	s.Keep() // changes nothing
	s.agentIs(kept)
	testwait.For(t, s.command.Runs)

	s.command.Fails("The key has expired.")
	s.Stop()
	s.restart()
	s.Keep()
	s.agentBecomes(harness.Hosted{Missing: "This computer could not be connected to latere.ai.", Command: "latere devices connect", Connection: harness.ConnectionKept})
	s.command.Fails("")
	testwait.For(t, s.command.Runs)
	s.agentBecomes(kept)
	s.Stop()

	if terms, err := s.Connect(t.Context(), ""); err != nil || terms != nil {
		t.Errorf("somebody who has agreed before is asked again: %+v, %v", terms, err)
	}
	s.Stop()
	s.command.Forget()
	s.Keep()
	testwait.For(t, s.command.Runs)
	s.agentBecomes(off) // and is asked again
}

// A server that dies leaves it running. The next one finds it where it is written down, as the
// agents are.
func TestTheCommandIsWrittenDown(t *testing.T) {
	s := signedIn(t)
	s.connects()
	files, err := filepath.Glob(filepath.Join(s.running, "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("written down is %v, %v, want the command", files, err)
	}
	s.Stop()
	if left, err := filepath.Glob(filepath.Join(s.running, "*.json")); err != nil || len(left) != 0 {
		t.Errorf("after its end, written down is %v, %v", left, err)
	}
	if err := os.RemoveAll(s.running); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.running, nil, 0o600); err != nil { // nothing can be written down
		t.Fatal(err)
	}
	if _, err := s.Connect(t.Context(), ""); err == nil {
		t.Error("a command runs that the next server would not find")
	}
}

// Whoever signs out is not connected any more.
func TestSomebodySignsOut(t *testing.T) {
	s := signedIn(t)
	s.connects()
	if err := os.Remove(s.signIn); err != nil {
		t.Fatal(err)
	}
	testwait.For(t, func() bool { return !s.command.Runs() })
	s.agentIs(harness.Hosted{})
	if _, err := s.Connect(t.Context(), ""); !errors.Is(err, login.ErrNone) {
		t.Errorf("Connect = %v", err)
	}
}

// Another program may connect the computer, such as one in a terminal. The server has none of its
// own then, and shares its folder there when the person wants that.
func TestAnotherProgramConnects(t *testing.T) {
	s := signedIn(t)
	other := t.TempDir()
	program := atlateretest.Connect(t, other)
	t.Setenv("XDG_STATE_HOME", program.State)
	s.agentIs(off)
	terms, err := s.Connect(t.Context(), "")
	if err != nil || terms == nil || len(terms.Facts) != 2 || len(program.Shared()) != 1 {
		t.Fatalf("Connect = %+v, %v; shared is %v", terms, err, program.Shared())
	}
	program.Share(atlateretest.Folder{Path: other, Write: true}, atlateretest.Folder{Path: s.folder})
	s.connects()
	if got := program.Shared(); len(got) != 2 || got[0].Path != other || got[1] != (atlateretest.Folder{Path: s.folder, Write: true}) {
		t.Errorf("shared is %v", got)
	}
	s.agentIs(kept)
	s.Stop()
	s.agentIs(harness.Hosted{Ready: true, Connection: harness.ConnectedByAnother})
	if terms, err := s.Connect(t.Context(), ""); err != nil || terms != nil {
		t.Errorf("there is nothing to agree to, and Connect = %+v, %v", terms, err)
	}
	s.Stop()
	program.Is("starting")
	s.agentIs(harness.Hosted{Missing: "This computer cannot reach latere.ai at the moment.", Connection: harness.ConnectedByAnother})
	program.Is("online")
	program.Share()
	program.AsksFirst()
	if _, err := s.Connect(t.Context(), ""); !errors.Is(err, atlatere.ErrAsksFirst) {
		t.Errorf("where each session is asked for, Connect = %v", err)
	}
}

// Without the command another program can have the connection, and nothing takes it over.
func TestWithoutTheCommand(t *testing.T) {
	s := signedIn(t)
	t.Setenv("PATH", t.TempDir())
	install := harness.Hosted{Missing: "Install the latere command to connect this computer.", Page: "https://github.com/latere-ai/latere-cli#install"}
	s.agentIs(install)
	if _, err := s.Connect(t.Context(), ""); !errors.Is(err, connection.ErrNoCommand) {
		t.Errorf("Connect = %v", err)
	}
	s.Keep()
	s.agentIs(install)
	s.Stop()
	program := atlateretest.Connect(t, s.folder)
	t.Setenv("XDG_STATE_HOME", program.State)
	s.agentIs(harness.Hosted{Ready: true})
	program.Share()
	if got := s.Agent(t.Context()); got.Connection != "" || got.Missing == "" || got.Page != "" {
		t.Errorf("the folder is not shared, and the agent is %+v", got)
	}
}

func TestWhatLatereRefuses(t *testing.T) {
	s := signedIn(t)
	s.command.Full(true)
	terms, err := s.Connect(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Connect(t.Context(), terms.Consent)
	if refused, ok := errors.AsType[*atlatere.RefusedError](err); !ok || refused.Code != "device_limit" {
		t.Errorf("Connect = %v", err)
	}
	if s.command.Runs() {
		t.Error("the command runs for a computer that is not connected")
	}
	s.command.Fails("No sandbox.")
	if _, err := s.Connect(t.Context(), terms.Consent); err == nil {
		t.Error("the command does not start, and there is no error")
	}
}

func TestNoConnectionWithWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("about Windows")
	}
	service := lateretest.NewService(t)
	t.Setenv("AUTH_URL", service.URL)
	file := filepath.Join(t.TempDir(), "auth-token.json")
	t.Setenv("LATERE_AUTH_TOKEN_FILE", file)
	service.SaveSignIn(file, "latere-cli")
	k := connection.New(connection.Place{Lookup: os.Getenv, Folder: t.TempDir()})
	if got := k.Agent(t.Context()); got.Connection != "" || got.Missing != atlateretest.NotConnected() {
		t.Errorf("the agent is %+v", got)
	}
	if _, err := k.Connect(t.Context(), ""); err == nil {
		t.Error("Connect has no error")
	}
}
