// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package login_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }

// computer gives the test a home without a sign-in, and returns where one would be.
func computer(t *testing.T) (file string) {
	t.Helper()
	testenv.CheckSignIn(t)
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(name, home)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	return filepath.Join(home, ".config", "latere", "auth-token.json")
}

func open(t *testing.T, at *lateretest.Service) *login.Keeper {
	t.Helper()
	k, err := login.Open(t.Context(), oidc.Config{AuthURL: at.URL, CookieName: "__Host-latere-session-1"}, "")
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// signInFile is what the latere command finds.
type signInFile struct {
	Access  string    `json:"access_token"`
	Refresh string    `json:"refresh_token"`
	Client  string    `json:"client_id"`
	Type    string    `json:"token_type"`
	Expires time.Time `json:"expires_at"`
	Issued  time.Time `json:"issued_at"`
}

func in(t *testing.T, file string) signInFile {
	t.Helper()
	content, err := wholefile.Read(file)
	if err != nil {
		t.Fatal(err)
	}
	var s signInFile
	if err := json.Unmarshal(content, &s, json.RejectUnknownMembers(true)); err != nil {
		t.Fatalf("%v in %s", err, content)
	}
	return s
}

func TestTheFileIsThatOfTheLatereCommand(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	k := open(t, service)
	if who := k.Who(); who != "" || k.File() != file {
		t.Fatalf("%q is signed in, in %s; want nobody, in %s", who, k.File(), file)
	}
	code, err := k.Code(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Confirmed(t.Context(), code); err != nil {
		t.Fatal(err)
	}
	s := in(t, file)
	if s.Client != "wallfacer" || s.Type != "Bearer" || !service.Holds(s.Refresh) || time.Until(s.Expires) < 10*time.Minute || time.Since(s.Issued) > time.Minute {
		t.Errorf("the file has %+v", s)
	}
	if info, err := os.Stat(file); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("others can read the file: %v, %v", info, err)
	}
	if k.Who() != "u-1" {
		t.Errorf("%q is signed in, want u-1", k.Who())
	}

	t.Run("and the other way round", func(t *testing.T) {
		service.SignInAs("u-2")
		service.SaveSignIn(file, "latere-cli")
		if token, err := k.Token(t.Context()); err != nil || token != in(t, file).Access || k.Who() != "u-2" {
			t.Errorf("Token = %q, %v for %q", token, err, k.Who())
		}
	})
	t.Run("or another one that is named", func(t *testing.T) {
		other := filepath.Join(t.TempDir(), "other.json")
		t.Setenv("LATERE_AUTH_TOKEN_FILE", other)
		if path, err := login.Path(os.Getenv); path != other || err != nil {
			t.Errorf("Path = %q, %v", path, err)
		}
	})
}

// An agent is a program of its own, with variables that Wallfacer has set for it. It finds the same
// sign-in by them, also when those of Wallfacer say something else.
func TestAnotherProgramFindsTheSignInByItsVariables(t *testing.T) {
	computer(t)
	service := lateretest.NewService(t)
	file := filepath.Join(t.TempDir(), "auth-token.json")
	service.SaveSignIn(file, "latere-cli")
	variables := map[string]string{"LATERE_AUTH_TOKEN_FILE": file, "AUTH_URL": service.URL}
	k, err := login.Found(func(name string) string { return variables[name] })
	if err != nil {
		t.Fatal(err)
	}
	if k.File() != file || k.Who() != "u-1" {
		t.Errorf("%q is signed in, in %s; want u-1, in %s", k.Who(), k.File(), file)
	}
	service.ActFor("api.latere.ai")
	if token, err := k.Actor(t.Context(), "api.latere.ai"); err != nil || token == "" {
		t.Errorf("Actor = %q, %v", token, err)
	}
	delete(variables, "AUTH_URL")
	if k, err = login.Found(func(name string) string { return variables[name] }); err != nil || k.Who() != "" || k.Service() != login.Service {
		t.Errorf("%q is signed in at %s (%v), with a sign-in of another service", k.Who(), k.Service(), err)
	}
}

// A sign-in is of the person. One for an organization is what another service needs that knows its
// members only by the token.
func TestASignInForAnOrganization(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	k := open(t, service)
	signIn := func(organization string) {
		t.Helper()
		code, err := k.Code(t.Context(), organization)
		if err != nil {
			t.Fatal(err)
		}
		if err := k.Confirmed(t.Context(), code); err != nil {
			t.Fatal(err)
		}
	}
	service.LetTokensLast(time.Minute)
	signIn("o-1")
	if of := k.Organization(); of != "o-1" {
		t.Errorf("the sign-in is for %q, want o-1", of)
	}
	service.LetTokensLast(time.Hour)
	before := in(t, file).Access
	if token, err := k.Token(t.Context()); err != nil || token == before || k.Organization() != "o-1" {
		t.Errorf("the sign-in is for %q after it was renewed (%v), want o-1", k.Organization(), err)
	}
	signIn("")
	if of, asked := k.Organization(), service.Asked("/device/code"); of != "" || !asked[len(asked)-1].Has("org_id") {
		t.Errorf("the sign-in is for %q and asked for %v, want the person alone", of, asked[len(asked)-1])
	}
}

func TestASignInIsRenewedOnce(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	service.LetTokensLast(time.Minute)
	first := service.SaveSignIn(file, "latere-cli")
	service.LetTokensLast(time.Hour)

	// Several programs, each with many requests.
	var all sync.WaitGroup
	for range 4 {
		k := open(t, service)
		for range 4 {
			all.Go(func() {
				if _, err := k.Token(t.Context()); err != nil {
					t.Errorf("no token: %v", err)
				}
			})
		}
	}
	all.Wait()

	asked := service.Asked("/token")
	if len(asked) != 1 || asked[0].Get("refresh_token") != first || asked[0].Get("client_id") != "latere-cli" {
		t.Errorf("the service was asked %v; want once, for the program of the sign-in", asked)
	}
	if s := in(t, file); s.Client != "latere-cli" || s.Refresh == first || !service.Holds(s.Refresh) {
		t.Errorf("the file has %+v", s)
	}
}

func TestARenewalIsKeptWhenNobodyWaitsForIt(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	service.LetTokensLast(time.Minute)
	first := service.SaveSignIn(file, "wallfacer")
	k := open(t, service)
	ctx, leave := context.WithCancel(t.Context())
	service.Meanwhile(leave)
	if _, err := k.Token(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Token = %v after its caller has left", err)
	}
	testwait.For(t, func() bool { return in(t, file).Refresh != first })
	if s := in(t, file); !service.Holds(s.Refresh) {
		t.Errorf("the file has %+v, which the service does not take", s)
	}
}

func TestASignInThatHasEnded(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	service.LetTokensLast(time.Minute)
	refresh := service.SaveSignIn(file, "wallfacer")
	k := open(t, service)
	end(t, service, refresh)
	for range 2 {
		if _, err := k.Token(t.Context()); !errors.Is(err, login.ErrEnded) {
			t.Errorf("Token = %v, want ErrEnded", err)
		}
	}
	if asked := service.Asked("/token"); len(asked) != 1 {
		t.Errorf("the service was asked %d times for what it has refused", len(asked))
	}
	if who := k.Who(); who != "" {
		t.Errorf("%q is still signed in", who)
	}
	if person, err := k.Person(t.Context()); person != nil || !errors.Is(err, login.ErrEnded) {
		t.Errorf("Person = %v, %v", person, err)
	}

	t.Run("counts again after somebody has signed in anew", func(t *testing.T) {
		service.SaveSignIn(file, "latere-cli")
		if _, err := k.Token(t.Context()); err != nil || k.Who() != "u-1" {
			t.Errorf("Token = %v for %q", err, k.Who())
		}
	})
	t.Run("also when that was at the same moment", func(t *testing.T) {
		end(t, service, service.SaveSignIn(file, "wallfacer"))
		service.LetTokensLast(time.Hour)
		service.Meanwhile(func() { service.SaveSignIn(file, "latere-cli") })
		if token, err := k.Token(t.Context()); err != nil || token != in(t, file).Access {
			t.Errorf("Token = %q, %v", token, err)
		}
	})
}

// end ends a sign-in at the service, as its website does.
func end(t *testing.T, service *lateretest.Service, refresh string) {
	t.Helper()
	answer, err := http.PostForm(service.URL+"/revoke", url.Values{"token": {refresh}, "client_id": {"wallfacer"}})
	if err != nil || answer.StatusCode != http.StatusOK {
		t.Fatalf("revoke = %v, %v", answer, err)
	}
	_ = answer.Body.Close()
}

func TestWhileTheServiceIsAway(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	service.LetTokensLast(time.Minute)
	service.SaveSignIn(file, "wallfacer")
	k := open(t, service)
	service.GoAway(true)
	if token, err := k.Token(t.Context()); err != nil || token != in(t, file).Access {
		t.Errorf("Token = %q, %v; want the one that holds for a minute more", token, err)
	}
	service.LetTokensLast(-time.Minute)
	service.SaveSignIn(file, "wallfacer")
	if _, err := k.Token(t.Context()); err == nil || errors.Is(err, login.ErrEnded) {
		t.Errorf("Token = %v; want an error that does not say that the sign-in has ended", err)
	}
	service.GoAway(false)
	service.LetTokensLast(time.Hour)
	if _, err := k.Token(t.Context()); err != nil {
		t.Errorf("Token = %v when the service answers again", err)
	}
}

func TestEnd(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	k := open(t, service)
	if err := k.End(t.Context()); err != nil {
		t.Errorf("End = %v while nobody is signed in", err)
	}
	for _, away := range []bool{false, true} {
		refresh := service.SaveSignIn(file, "latere-cli")
		service.GoAway(away)
		if err := k.End(t.Context()); err != nil {
			t.Errorf("End = %v, while the service is away: %v", err, away)
		}
		if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the sign-in is still there: %v", err)
		}
		if service.Holds(refresh) != away {
			t.Errorf("the service takes the sign-in: %v", !away)
		}
	}
}

// The latere command has the file open for the moment in which it reads it, and waits for nobody.
// Windows neither replaces nor deletes it then. Everywhere else this passes by itself.
func TestWhileTheLatereCommandReads(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	service.LetTokensLast(time.Minute)
	first := service.SaveSignIn(file, "latere-cli")
	service.LetTokensLast(time.Hour)
	k := open(t, service)

	read(t, file)
	if _, err := k.Token(t.Context()); err != nil || in(t, file).Refresh == first {
		t.Errorf("the sign-in was not renewed: %v", err)
	}
	read(t, file)
	if err := k.End(t.Context()); err != nil {
		t.Errorf("End = %v", err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the sign-in is still there: %v", err)
	}
}

// read has the file open for a while.
func read(t *testing.T, file string) {
	t.Helper()
	reading, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	var done sync.WaitGroup
	done.Add(1)
	time.AfterFunc(50*time.Millisecond, func() {
		defer done.Done()
		_ = reading.Close()
	})
	t.Cleanup(done.Wait)
}

// A file that nobody can read is no reason to say that nobody is signed in. Signing out and signing
// in go on to work, because they end it.
func TestADamagedSignIn(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	k := open(t, service)
	service.SaveSignIn(file, "wallfacer")
	damage := func(file string) {
		t.Helper()
		err := os.MkdirAll(filepath.Dir(file), 0o700)
		if err == nil {
			err = os.WriteFile(file, []byte(`{"access_token":`), 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}

	damage(file)
	if _, err := k.Token(t.Context()); err == nil || errors.Is(err, login.ErrNone) || !strings.Contains(err.Error(), file) {
		t.Errorf("Token = %v, want an error that names the file", err)
	}
	if person, err := k.Person(t.Context()); person != nil || err == nil || errors.Is(err, login.ErrNone) {
		t.Errorf("Person = %v, %v", person, err)
	}
	if _, err := k.Actor(t.Context(), "wallfacer"); err == nil || errors.Is(err, login.ErrNotGiven) {
		t.Errorf("Actor = %v", err)
	}
	code, err := k.Code(t.Context(), "")
	if err == nil {
		err = k.Confirmed(t.Context(), code)
	}
	if err != nil || k.Who() != "u-1" {
		t.Errorf("a new sign-in is that of %q, %v", k.Who(), err)
	}
	damage(file)
	if err := k.End(t.Context()); err != nil {
		t.Errorf("End = %v", err)
	}
	if _, err := k.Token(t.Context()); !errors.Is(err, login.ErrNone) {
		t.Errorf("Token = %v after the sign-out", err)
	}

	// That of an earlier Wallfacer holds up nobody either.
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	damage(filepath.Join(dir, "latere", "token.json"))
	k, err = login.Open(t.Context(), oidc.Config{AuthURL: service.URL}, "")
	if err == nil || k == nil {
		t.Fatalf("Open = %v, %v; want both", k, err)
	}
	service.SaveSignIn(file, "latere-cli")
	if k.Who() != "u-1" {
		t.Errorf("%q is signed in", k.Who())
	}
}

// Where the folder of the sign-in cannot be made, a sign-in fails and says so.
func TestASignInThatCannotBeSaved(t *testing.T) {
	file := computer(t)
	k := open(t, lateretest.NewService(t))
	code, err := k.Code(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.MkdirAll(filepath.Dir(filepath.Dir(file)), 0o700), os.WriteFile(filepath.Dir(file), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	if err := k.Confirmed(t.Context(), code); err == nil {
		t.Error("the sign-in was not saved, and nobody is told")
	}
	if err := k.End(t.Context()); err == nil {
		t.Error("the sign-out could not look for a sign-in, and nobody is told")
	}
}

func TestACodeThatIsNotConfirmed(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	k := open(t, service)
	for answer, want := range map[string]error{"access_denied": login.ErrDenied, "expired_token": login.ErrExpired, "server_error": nil} {
		service.AnswerCodes(answer)
		code, err := k.Code(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		err = k.Confirmed(t.Context(), code)
		if err == nil || want != nil && !errors.Is(err, want) || want == nil && (errors.Is(err, login.ErrDenied) || errors.Is(err, login.ErrExpired)) {
			t.Errorf("%s: Confirmed = %v, want %v", answer, err, want)
		}
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("there is a sign-in: %v", err)
	}
}

func TestASignInAtAnotherService(t *testing.T) {
	file := computer(t)
	service, other := lateretest.NewService(t), lateretest.NewService(t)
	other.LetTokensLast(-time.Minute)
	other.SaveSignIn(file, "latere-cli")
	k := open(t, service)
	if _, err := k.Token(t.Context()); !errors.Is(err, login.ErrElsewhere) || k.Who() != "" {
		t.Errorf("Token = %v for %q", err, k.Who())
	}
	if err := k.End(t.Context()); !errors.Is(err, login.ErrElsewhere) {
		t.Errorf("End = %v", err)
	}
	code, err := k.Code(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Confirmed(t.Context(), code); !errors.Is(err, login.ErrElsewhere) || !strings.Contains(err.Error(), "LATERE_AUTH_TOKEN_FILE") {
		t.Errorf("Confirmed = %v, want what to do", err)
	}
	if s := in(t, file); !other.Holds(s.Refresh) {
		t.Errorf("the sign-in at the other service is gone: %+v", s)
	}
	for _, path := range []string{"/token", "/revoke"} {
		for _, form := range service.Asked(path) {
			if form.Get("refresh_token") != "" || form.Get("token") != "" {
				t.Errorf("the service was sent what another one has given: %s %v", path, form)
			}
		}
	}
}

func TestTheSignInOfAnEarlierWallfacerGoesOn(t *testing.T) {
	// earlier signs in as a Wallfacer did that had a file of its own.
	earlier := func(t *testing.T, service *lateretest.Service) (file, refresh string) {
		t.Helper()
		dir, err := os.UserConfigDir()
		if err != nil {
			t.Fatal(err)
		}
		access, refresh := service.SignIn("wallfacer")
		file = filepath.Join(dir, "latere", "token.json")
		content, err := json.Marshal(map[string]any{"access_token": access, "refresh_token": refresh, "expiry": time.Now().Add(-time.Hour)}, jsonopt.Write)
		if err == nil {
			err = os.MkdirAll(filepath.Dir(file), 0o700)
		}
		if err == nil {
			err = os.WriteFile(file, content, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
		return file, refresh
	}
	isThere := func(file string) bool { _, err := os.Stat(file); return err == nil }

	t.Run("in the file of the computer, and only there", func(t *testing.T) {
		file := computer(t)
		service := lateretest.NewService(t)
		was, refresh := earlier(t, service)
		k := open(t, service)
		if s := in(t, file); s.Refresh != refresh || s.Client != "wallfacer" || isThere(was) {
			t.Errorf("the file has %+v; the earlier one is there: %v", s, isThere(was))
		}
		if _, err := k.Token(t.Context()); err != nil {
			t.Errorf("no token: %v", err)
		}
	})
	t.Run("unless the computer has one", func(t *testing.T) {
		file := computer(t)
		service := lateretest.NewService(t)
		refresh := service.SaveSignIn(file, "latere-cli")
		was, _ := earlier(t, service)
		open(t, service)
		if s := in(t, file); s.Refresh != refresh || isThere(was) {
			t.Errorf("the file has %+v; the earlier one is there: %v", s, isThere(was))
		}
	})
	t.Run("but what is of another program stays", func(t *testing.T) {
		file := computer(t)
		was, _ := earlier(t, lateretest.NewService(t))
		open(t, lateretest.NewService(t))
		if isThere(file) || !isThere(was) {
			t.Errorf("the file is there: %v; that of the other program: %v", isThere(file), isThere(was))
		}
	})
	t.Run("and stays where it is for somebody who names a file", func(t *testing.T) {
		computer(t)
		service := lateretest.NewService(t)
		was, _ := earlier(t, service)
		t.Setenv("LATERE_AUTH_TOKEN_FILE", filepath.Join(t.TempDir(), "other.json"))
		if k := open(t, service); k.Who() != "" || !isThere(was) {
			t.Errorf("%q is signed in; the earlier file is there: %v", k.Who(), isThere(was))
		}
	})
}

func TestPerson(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	k := open(t, service)
	if person, err := k.Person(t.Context()); person != nil || !errors.Is(err, login.ErrNone) {
		t.Errorf("Person = %v, %v while nobody is signed in", person, err)
	}
	service.PutIn(lateretest.Organization{ID: "o-1", Name: "Acme", Owner: true})
	service.SaveSignIn(file, "latere-cli")
	for range 2 {
		person, err := k.Person(t.Context())
		if err != nil || person.Sub != "u-1" || person.Name != "Ada" || !slices.Equal(person.Organizations, []login.Organization{{ID: "o-1", Name: "Acme", Owner: true}}) {
			t.Fatalf("Person = %+v, %v", person, err)
		}
	}
	if asked := service.Asked("/me/orgs"); len(asked) != 1 {
		t.Errorf("the service was asked %d times for the same", len(asked))
	}

	// Somebody else, whose organizations cannot be told now.
	service.SignInAs("u-2")
	service.SaveSignIn(file, "latere-cli")
	service.GoAway(true)
	if person, err := k.Person(t.Context()); err == nil || person == nil || person.Sub != "u-2" || person.Organizations != nil {
		t.Errorf("Person = %+v, %v; want u-2 with organizations that are not known", person, err)
	}
	service.GoAway(false)

	// Whoever does not wait for the answer learns nothing about the service, and the next one asks it.
	service.SignInAs("u-3")
	service.SaveSignIn(file, "latere-cli")
	gone, leave := context.WithCancel(t.Context())
	leave()
	if _, err := k.Person(gone); err == nil {
		t.Error("Person has an answer that nobody waited for")
	}
	if person, err := k.Person(t.Context()); err != nil || person.Sub != "u-3" || len(person.Organizations) != 1 {
		t.Errorf("Person = %+v, %v; want u-3 with an organization", person, err)
	}
}

func TestActor(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	service.SaveSignIn(file, "wallfacer")
	k := open(t, service)
	if token, err := k.Actor(t.Context(), "wallfacer"); err != nil || token == "" || token == in(t, file).Access {
		t.Errorf("Actor = %q, %v", token, err)
	}
	if token, err := k.Actor(t.Context(), "elsewhere"); err == nil {
		t.Errorf("Actor = %q for a service that the program may not ask", token)
	} else if !errors.Is(err, login.ErrNotGiven) {
		t.Errorf("Actor = %v, want ErrNotGiven", err)
	}
	k = open(t, service) // the other one has a token still
	service.GoAway(true)
	if token, err := k.Actor(t.Context(), "wallfacer"); err == nil || errors.Is(err, login.ErrNotGiven) {
		t.Errorf("Actor = %q, %v while the service is away", token, err)
	}
}

func TestNoCodesForThisProgram(t *testing.T) {
	computer(t)
	service := lateretest.NewService(t)
	service.RefuseCodes()
	if _, err := open(t, service).Code(t.Context(), ""); !errors.Is(err, login.ErrNoCodes) {
		t.Errorf("Code = %v, want ErrNoCodes", err)
	}
	service.GoAway(true)
	if _, err := open(t, service).Code(t.Context(), ""); err == nil || errors.Is(err, login.ErrNoCodes) {
		t.Errorf("Code = %v while the service is away", err)
	}
}

func TestSignInWithABrowser(t *testing.T) {
	file := computer(t)
	service := lateretest.NewService(t)
	k := open(t, service)
	// go sends the browser somewhere, with the cookies that it has got.
	var cookies []*http.Cookie
	visit := func(page http.HandlerFunc, address string) *http.Response {
		r := httptest.NewRequest(http.MethodGet, address, nil)
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		page(w, r)
		cookies = append(cookies, w.Result().Cookies()...)
		return w.Result()
	}
	begin := func(w http.ResponseWriter, r *http.Request) { k.Begin(w, r, "") }
	page := visit(begin, "http://localhost:8080/login?return_to=%2Fsettings&org_id=o-1").Header.Get("Location")
	if at, err := url.Parse(page); err != nil || !at.Query().Has("org_id") || at.Query().Get("org_id") != "" {
		t.Errorf("the page is %s; want a sign-in of the person alone", page)
	}
	noFollow := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	confirmed, err := noFollow.Get(page)
	if err != nil {
		t.Fatal(err)
	}
	_ = confirmed.Body.Close()
	cookies = append(cookies, &http.Cookie{Name: "latere-session-1", Value: "from an earlier Wallfacer"})

	last := visit(k.Finish, confirmed.Header.Get("Location"))
	if last.StatusCode != http.StatusFound || last.Header.Get("Location") != "/settings" {
		t.Errorf("the browser goes to %s (%d)", last.Header.Get("Location"), last.StatusCode)
	}
	if s := in(t, file); s.Client != "wallfacer" || !service.Holds(s.Refresh) || k.Who() != "u-1" {
		t.Errorf("the file has %+v", s)
	}
	for _, c := range last.Cookies() {
		if c.MaxAge >= 0 {
			t.Errorf("the browser keeps %s", c.Name)
		}
	}
	if gone := slices.ContainsFunc(last.Cookies(), func(c *http.Cookie) bool { return c.Name == "latere-session-1" }); !gone {
		t.Error("the browser keeps the session of an earlier Wallfacer")
	}

	t.Run("that comes from elsewhere", func(t *testing.T) {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if answer := visit(k.Finish, "http://localhost:8080/callback?state=guessed&code=x"); answer.StatusCode != http.StatusFound {
			t.Errorf("the answer is %d", answer.StatusCode)
		}
		if k.Who() != "" {
			t.Error("a website can sign this computer in")
		}
	})
	if to, err := url.Parse(k.EndIn(httptest.NewRequest(http.MethodPost, "/logout", nil))); err != nil || !strings.HasPrefix(to.String(), service.URL) || to.Query().Get("post_logout_redirect_uri") != "http://localhost:8080/" {
		t.Errorf("the browser signs out at %s, %v", to, err)
	}
}
