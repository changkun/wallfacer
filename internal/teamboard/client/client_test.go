// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package client_test

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/server/servertest"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/teamboard/client"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

const address = "git@example.com:acme/app.git"

// of returns the client of a computer that a member has joined with.
func of(team *servertest.Team, m servertest.Member) *client.Client {
	c := m.Computer()
	return client.New(func() (joining.Server, string, bool) { return joining.Server(team.URL), c.Token, true })
}

// clone returns the folder of somebody who can do this with the repository in host.
func clone(t *testing.T, host string, access testrepo.Access) (folder string, folders map[string]string) {
	t.Helper()
	folder = testrepo.New(t, "a.md", "A")
	testrepo.Behind(t, folder, address, host, access)
	return folder, map[string]string{coordinator.RepoKey(folder): folder}
}

func found(t *testing.T, folder string) teamboard.Found {
	t.Helper()
	keys, err := boardkey.Find(t.Context(), folder)
	if err != nil {
		t.Fatal(err)
	}
	return teamboard.Found{Keys: map[string]map[string]string{coordinator.RepoKey(folder): keys.Boards}}
}

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// A board goes from one computer to another by the repository that both can read, and by
// nothing else.
func TestABoardIsSharedByItsRepository(t *testing.T) {
	team, ada := servertest.New(t)
	hers, his := of(team, ada), of(team, team.Add("Bob"))
	host := testrepo.New(t, "a.md", "A")
	adas, all := clone(t, host, testrepo.Write)
	bobs, _ := clone(t, host, testrepo.Read)
	ctx := t.Context()

	id := must(hers.Share(ctx, "App", all))(t)
	if seen := must(his.Show(ctx, teamboard.Found{}))(t); len(seen) != 0 {
		t.Errorf("without a key there is %+v", seen)
	}
	if seen := must(his.Show(ctx, found(t, bobs)))(t); len(seen) != 1 || seen[0].ID != id || seen[0].Name != "App" {
		t.Fatalf("with the key there is %+v", seen)
	}

	k := must(his.Write(ctx, id, teamboard.NewTask{Text: teamboard.Text{Text: "Something"}}))(t)
	must(his.Edit(ctx, id, k.ID, teamboard.TextChange{Text: teamboard.Text{Text: "Something else"}, Version: 1}))(t)
	must(hers.Own(ctx, id, k.ID, teamboard.OwnerChange{Do: teamboard.Take}))(t)
	ok(t, hers.Say(ctx, id, k.ID, "On it"))
	ok(t, hers.Report(ctx, id, k.ID, teamboard.Standing{Status: teamboard.Waiting}))
	if v := must(his.Look(ctx, id, 0))(t); len(v.Tasks) != 1 || v.Tasks[0].Owner != ada.ID || v.Tasks[0].Status != teamboard.Waiting {
		t.Errorf("the board has %+v", v.Tasks)
	}
	if d := must(his.Task(ctx, id, k.ID))(t); d.Wrote.Text != "Something else" || d.Messages != 1 {
		t.Errorf("the task is %+v", d)
	}
	_, err := his.Edit(ctx, id, k.ID, teamboard.TextChange{Text: teamboard.Text{Text: "No"}, Version: 2})
	if !client.IsRefused(err, "task_at_work") || client.IsRefused(err, "not_found") {
		t.Errorf("a refusal is %v", err)
	}
	if status, answer, err := his.Pass(ctx, http.MethodGet, "/"+id+"/tasks/none", nil); err != nil || status != http.StatusNotFound || !strings.Contains(string(answer), "not_found") {
		t.Errorf("a page gets %d %s, %v", status, answer, err)
	}

	before := found(t, adas)
	ok(t, hers.Renew(ctx, id, all))
	if repo := coordinator.RepoKey(adas); before.Keys[repo][id] == found(t, bobs).Keys[repo][id] {
		t.Error("the new key is the old one")
	}
	if seen := must(of(team, team.Add("Eve")).Show(ctx, before))(t); len(seen) != 0 {
		t.Errorf("with the old key there is %+v", seen)
	}
	ok(t, hers.TakeDown(ctx, id, all))
	if keys := found(t, bobs).Keys[coordinator.RepoKey(adas)]; len(keys) != 0 {
		t.Errorf("the board is gone, and its key is %v", keys)
	}
	if err := hers.TakeDown(ctx, id, all); !client.IsRefused(err, "not_found") {
		t.Errorf("a board that is gone: %v", err)
	}
}

// Without a key in all of its repositories there is no board, and nothing is left.
func TestShare_LeavesNothingHalfDone(t *testing.T) {
	team, ada := servertest.New(t)
	hers := of(team, ada)
	host := testrepo.New(t, "a.md", "A")
	folder, all := clone(t, host, testrepo.Write)
	secret := testrepo.New(t, "a.md", "A")
	testrepo.Behind(t, secret, "git@example.com:acme/secret.git", testrepo.New(t, "a.md", "A"), testrepo.Read)
	all[coordinator.RepoKey(secret)] = secret

	_, err := hers.Share(t.Context(), "App", all)
	if refused, is := errors.AsType[*client.KeyError](err); !is || refused.Repository != coordinator.RepoKey(secret) || !strings.Contains(err.Error(), "acme/secret") {
		t.Errorf("err = %v", err)
	}
	delete(all, coordinator.RepoKey(secret))
	if _, err := hers.Share(t.Context(), " ", all); !client.IsRefused(err, "name_invalid") {
		t.Errorf("without a name: %v", err)
	}
	if keys := found(t, folder).Keys[coordinator.RepoKey(folder)]; len(keys) != 0 {
		t.Errorf("there is no board, and its keys are %v", keys)
	}
	all[coordinator.RepoKey(secret)] = secret
	if err := hers.Renew(t.Context(), "none", all); errors.Unwrap(err) == nil {
		t.Errorf("new keys: %v", err)
	}
}

func TestWithoutAServer(t *testing.T) {
	alone := client.New(func() (joining.Server, string, bool) { return "", "", false })
	if _, err := alone.Show(t.Context(), teamboard.Found{}); !errors.Is(err, client.ErrNoServer) {
		t.Errorf("err = %v", err)
	}
	if _, _, err := alone.Pass(t.Context(), http.MethodGet, "", nil); !errors.Is(err, client.ErrNoServer) {
		t.Errorf("err = %v", err)
	}
	team, ada := servertest.New(t)
	hers := of(team, ada)
	team.Down(true)
	if _, _, err := hers.Pass(t.Context(), http.MethodGet, "", nil); err == nil {
		t.Error("what stands in front of a server that is away is taken for its answer")
	}
	team.Down(false)
	if status, _, err := hers.Pass(t.Context(), http.MethodGet, "", nil); err != nil || status != http.StatusOK {
		t.Errorf("status = %d, %v", status, err)
	}
	stranger := client.New(func() (joining.Server, string, bool) { return joining.Server(team.URL), "guessed", true })
	if _, err := stranger.Look(t.Context(), "none", 0); !errors.Is(err, joining.ErrGone) {
		t.Errorf("err = %v", err)
	}
	if _, _, err := client.New(func() (joining.Server, string, bool) { return "http://127.0.0.1:1", "x", true }).Pass(t.Context(), http.MethodGet, "", nil); err == nil {
		t.Error("nobody is there, and it is no error")
	}
}

// A client can be for one organization only, whatever the computer joins next.
func TestWhile(t *testing.T) {
	team, ada := servertest.New(t)
	in := true
	hers := of(team, ada).While(func() bool { return in })
	if boards := must(hers.List(t.Context()))(t); len(boards) != 0 {
		t.Errorf("there is %+v", boards)
	}
	in = false
	if _, err := hers.List(t.Context()); !errors.Is(err, client.ErrNoServer) {
		t.Errorf("err = %v", err)
	}
}

// What goes with the tasks comes to the others as it was.
func TestWhatGoesWithTheTasks(t *testing.T) {
	team, ada := servertest.New(t)
	bob := team.Add("Bob")
	adas, bobs := ada.Computer(), bob.Computer()
	at := func(c servertest.Computer) *client.Client {
		return client.New(func() (joining.Server, string, bool) { return joining.Server(team.URL), c.Token, true })
	}
	id, ctx := team.Share("App", adas, bobs), t.Context()
	hers, his := at(adas), at(bobs)

	content := bytes.Repeat([]byte("\x00\xffa"), 6<<20) // more than another answer of a server may have
	file := uuid.New()
	if f := must(hers.KeepFile(ctx, id, file, "Größe & Form.bin", content))(t); f.ID != file || f.Size != int64(len(content)) || f.Type != "application/octet-stream" {
		t.Errorf("the file is %+v", f)
	}
	if name, got, err := his.OpenFile(ctx, id, file); err != nil || name != "Größe & Form.bin" || !bytes.Equal(got, content) {
		t.Errorf("he gets %d bytes of %q, %v", len(got), name, err)
	}
	if _, _, err := his.OpenFile(ctx, id, uuid.New()); !client.IsRefused(err, "not_found") {
		t.Errorf("a file that is not there: %v", err)
	}

	p := must(hers.PutProject(ctx, id, teamboard.Project{ID: "p1", Name: "Search"}))(t)
	if v := must(his.Look(ctx, id, 0))(t); len(v.Projects) != 1 || v.Projects[0].Name != "Search" || p.Version != 1 || v.NotesAt != 0 {
		t.Errorf("he sees %+v", v)
	}

	note := uuid.NewString()
	must(his.PutNote(ctx, id, note, teamboard.NoteChange{NoteText: teamboard.NoteText{Title: "Said", Text: "All"}}))(t)
	if all := must(hers.Notes(ctx, id))(t); len(all) != 1 || all[0] != (teamboard.NoteVersion{ID: note, Version: 1}) {
		t.Errorf("the notes are %+v", all)
	}
	if n := must(hers.Note(ctx, id, note))(t); n.Title != "Said" || n.SharedBy != bob.ID {
		t.Errorf("the note is %+v", n)
	}
	ok(t, his.TakeNoteBack(ctx, id, note))
	if all := must(hers.Notes(ctx, id))(t); len(all) != 0 {
		t.Errorf("the notes are %+v", all)
	}

	team.Down(true)
	if _, _, err := his.OpenFile(ctx, id, file); err == nil {
		t.Error("the server is away, and it is no error")
	}
	if _, err := his.KeepFile(ctx, id, file, "a", nil); err == nil {
		t.Error("the server is away, and it is no error")
	}
}
