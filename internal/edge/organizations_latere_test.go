// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace"
)

// atLatere starts a server whose person is signed in at the service and in these organizations.
func atLatere(t *testing.T, organizations ...lateretest.Organization) (*lateretest.Service, *workspaceServer) {
	t.Helper()
	isolateKeyGateEnv(t)
	service := lateretest.NewService(t)
	service.SignInAs("ada")
	service.PutIn(organizations...)
	service.SaveSignIn(signInFile(t), "latere-cli")
	s := newWorkspaceServer(t)
	s.env = "AUTH_URL=" + service.URL
	return service, s
}

// atLatereAre waits until these are the organizations at Latere.
func (s *workspaceServer) atLatereAre(want ...organizationAtLatere) {
	s.t.Helper()
	testwait.For(s.t, func() bool { return slices.Equal(s.organizations().Latere, want) })
}

// A workspace can belong to an organization at Latere that its person is in. It goes on to belong
// to it, by its name, when somebody else is signed in, or nobody, or when there is no network.
func TestOrganizationsAtLatere_HaveWorkspaces(t *testing.T) {
	service, s := atLatere(t, lateretest.Organization{ID: "o-2", Name: "Beta"}, lateretest.Organization{ID: "o-1", Name: "Acme"})
	s.add("app", store.TaskStatusWaiting)
	s.start()
	acme, beta := organizationAtLatere{"latere:o-1", "Acme", true}, organizationAtLatere{"latere:o-2", "Beta", true}
	s.atLatereAre(acme, beta)

	wantResponse(t, s.send(http.MethodPut, "/api/workspaces/app", `{"organization":"latere:o-3"}`), http.StatusUnprocessableEntity, "organization_not_joined")
	wantResponse(t, s.send(http.MethodPut, "/api/workspaces/app", `{"organization":"latere:o-1"}`), http.StatusOK, `"organization":"latere:o-1"`)
	wantResponse(t, s.send(http.MethodPost, "/api/workspaces", `{"name":"site","folders":["`+filepath.ToSlash(t.TempDir())+`"],"organization":"latere:o-2"}`), http.StatusCreated, `"organization":"latere:o-2"`)
	// It shows its work to nobody: that is for the organizations that have a server.
	wantResponse(t, s.ask(http.MethodGet, "/api/workspaces"), http.StatusOK, `"shown":false`)

	if err := os.Remove(signInFile(t)); err != nil {
		t.Fatal(err)
	}
	acme.Member, beta.Member = false, false
	s.atLatereAre(acme, beta)
	wantResponse(t, s.send(http.MethodPut, "/api/workspaces/app", `{"organization":"latere:o-2"}`), http.StatusUnprocessableEntity, "organization_not_joined")
	wantResponse(t, s.send(http.MethodPut, "/api/workspaces/app", `{"name":"App","organization":"latere:o-1"}`), http.StatusOK, `"organization":"latere:o-1"`)
	wantResponse(t, s.send(http.MethodPut, "/api/workspaces/app", `{"organization":""}`), http.StatusOK, `"organization":""`)
	s.atLatereAre(beta)

	service.GoAway(true)
	kept, err := workspace.LoadGroups(s.configDir)
	if err != nil {
		t.Fatal(err)
	}
	s.sc.Shutdown()
	s.list = kept
	s.start()
	s.atLatereAre(beta)

	service.GoAway(false)
	service.SignInAs("grace")
	service.PutIn(lateretest.Organization{ID: "o-3", Name: "Chess"})
	service.SaveSignIn(signInFile(t), "latere-cli")
	s.atLatereAre(beta, organizationAtLatere{"latere:o-3", "Chess", true})
}

// commentServer is a server for comments that whoever runs Wallfacer has named. Each token that it
// is shown comes out of the channel.
func commentServer(t *testing.T, s *workspaceServer) (tokens chan string, at seat) {
	t.Helper()
	tokens = make(chan string, 16)
	server, at := serverHearing(t, func(r *http.Request) { tokens <- strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ") })
	s.env += "\nWALLFACER_COORDINATION_URL=" + coordinator.Address(string(server))
	return tokens, at
}

func (s *workspaceServer) commentsBecome(state connectionState) organizationsHere {
	s.t.Helper()
	var here organizationsHere
	testwait.For(s.t, func() bool { here = s.organizations(); return here.Comments == state })
	return here
}

// audienceOf returns for whom a token is made out, and whom it names.
func audienceOf(t *testing.T, token string) (audience, person string) {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("%q is no token", token)
	}
	content, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct{ Aud, Sub string }
	if err := errors.Join(err, json.Unmarshal(content, &claims, jsonopt.Read)); err != nil {
		t.Fatal(err)
	}
	return claims.Aud, claims.Sub
}

// The server for comments sees the person who is signed in by a token made out to it, and never
// the sign-in. It hears of the workspaces that belong to the person when they have signed in for
// themselves, and only of those of an organization when they have signed in for that: its other
// members see what the server gets then.
func TestComments_WithTheSignInAtLatere(t *testing.T) {
	service, s := atLatere(t, lateretest.Organization{ID: "o-1", Name: "Acme"}, lateretest.Organization{ID: "o-2", Name: "Beta"})
	tokens, at := commentServer(t, s)
	for i, organization := range []string{"", "latere:o-1", "latere:o-2", workspace.Personal} {
		name := []string{"free", "acme", "beta", "diary"}[i]
		folder, _ := s.add(name, store.TaskStatusWaiting)
		testrepo.Init(t, folder)
		testrepo.AtHost(t, folder, "git@example.com:team/"+name+".git", true)
		s.list[i].Organization = organization
	}
	hears := func(repositories ...string) {
		t.Helper()
		for heard := false; !heard; {
			heard = slices.Equal(arrives(t, at.reads), repositories)
		}
	}
	s.start()
	if here := s.commentsBecome(connectionStands); !slices.Equal(here.CommentsIn, []string{"free", "diary"}) {
		t.Errorf("a sign-in for the person has the comments in %q", here.CommentsIn)
	}
	hears("example.com/team/diary", "example.com/team/free")
	if audience, person := audienceOf(t, arrives(t, tokens)); audience != "wallfacer" || person != "ada" {
		t.Errorf("the server is shown a token for %q that names %q", audience, person)
	}

	service.SignInAs("grace")
	service.SignInFor("o-1")
	service.SaveSignIn(signInFile(t), "latere-cli")
	if _, person := audienceOf(t, arrives(t, tokens)); person != "grace" {
		t.Errorf("after another sign-in the server sees %q", person)
	}
	hears("example.com/team/acme")
	if here := s.commentsBecome(connectionStands); !slices.Equal(here.CommentsIn, []string{"acme"}) {
		t.Errorf("a sign-in for o-1 has the comments in %q", here.CommentsIn)
	}

	wantResponse(t, s.send(http.MethodPost, "/logout", ""), http.StatusOK, "redirect")
	s.commentsBecome(connectionSignedOut)
}

// The service gives a token for the server only to programs that it knows for it. When it gives
// none the console says so, and the service is not asked again and again.
func TestComments_WithoutAToken(t *testing.T) {
	service, s := atLatere(t)
	service.ActFor()
	commentServer(t, s)
	s.start()
	s.commentsBecome(connectionRefused)
	s.sc.Shutdown()
	keeper, err := login.Open(t.Context(), oidc.Config{AuthURL: service.URL}, "")
	if err != nil {
		t.Fatal(err)
	}
	before := len(service.Asked("/actor-tokens"))
	c := newCommenter(account{keeper: keeper, audience: login.Client})
	for range 3 {
		if token, ok := c.token(t.Context()); ok {
			t.Errorf("there is the token %q", token)
		}
	}
	if n := len(service.Asked("/actor-tokens")) - before; n != 1 {
		t.Errorf("the service was asked %d times for a token", n)
	}
	s.start()
	s.commentsBecome(connectionRefused)

	service.ActFor("wallfacer")
	service.SignInAs("grace")
	service.SaveSignIn(signInFile(t), "wallfacer")
	s.commentsBecome(connectionStands)
}

// A service that does not answer refuses nobody.
func TestComments_WhileTheServiceIsAway(t *testing.T) {
	service, s := atLatere(t)
	service.GoAway(true)
	commentServer(t, s)
	s.start()
	testwait.For(t, func() bool { return len(service.Asked("/actor-tokens")) > 0 })
	s.commentsBecome(connectionBegins)
	service.GoAway(false)
	s.commentsBecome(connectionStands)
}
