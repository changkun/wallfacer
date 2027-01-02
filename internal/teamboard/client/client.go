// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package client is the side of a computer when its person works on the boards of
// their team: it asks the server that the computer has joined, and makes the keys of a
// board in the repositories.
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/teamboard"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// A Client asks the server that this computer has joined. Its methods fail with
// [ErrNoServer] while there is none, with [ErrOld], with [joining.ErrGone] when the computer is no longer
// connected there, with a [joining.Refusal], or because the server cannot be reached.
type Client struct {
	at   func() (server joining.Server, token string, joined bool)
	code place.Place // where the folders of the repositories are
}

// ErrNoServer says that this computer has joined no server.
var ErrNoServer = errors.New("this computer has not joined a server")

// ErrOld says that the server is of a version from before teams shared boards.
var ErrOld = errors.New("the server knows no boards of a team")

// New returns a client of the server that at returns each time. The keys of boards go into the
// repositories at a place.
func New(at func() (server joining.Server, token string, joined bool), code place.Place) *Client {
	return &Client{at, code}
}

const root = "/api/edge/boards"

func (c *Client) send(ctx context.Context, method, path string, body, into any) error {
	return c.ask(func(server joining.Server, token string) error {
		return server.Send(ctx, method, root+path, token, body, into)
	})
}

func (c *Client) ask(what func(server joining.Server, token string) error) error {
	server, token, joined := c.at()
	if !joined {
		return ErrNoServer
	}
	err := what(server, token)
	if errors.Is(err, joining.ErrNoSignIn) { // which is what it says of any address that it does not have
		return ErrOld
	}
	return err
}

// IsRefused reports whether the server has refused something for the reason with this code.
func IsRefused(err error, code string) bool {
	refusal, ok := errors.AsType[*joining.Refusal](err)
	return ok && refusal.Code == code
}

// Show tells the server what the hosts say, and returns the boards that the person sees.
func (c *Client) Show(ctx context.Context, found teamboard.Found) ([]teamboard.Board, error) {
	var seen teamboard.Boards
	err := c.send(ctx, http.MethodPut, "/keys", found, &seen)
	return seen.Boards, err
}

// List returns the boards that the person sees.
func (c *Client) List(ctx context.Context) ([]teamboard.Board, error) {
	var seen teamboard.Boards
	err := c.send(ctx, http.MethodGet, "", nil, &seen)
	return seen.Boards, err
}

// Look returns what has changed on a board after a revision, and with 0 all of it.
func (c *Client) Look(ctx context.Context, board string, after int64) (v teamboard.View, err error) {
	err = c.send(ctx, http.MethodGet, "/"+board+"?after="+strconv.FormatInt(after, 10), nil, &v)
	return v, err
}

// Task returns all of a task.
func (c *Client) Task(ctx context.Context, board, task string) (d teamboard.Detail, err error) {
	err = c.send(ctx, http.MethodGet, "/"+board+"/tasks/"+task, nil, &d)
	return d, err
}

// Write puts a task on a board.
func (c *Client) Write(ctx context.Context, board string, n teamboard.NewTask) (k teamboard.Task, err error) {
	err = c.send(ctx, http.MethodPost, "/"+board+"/tasks", n, &k)
	return k, err
}

// Edit changes the text of a task.
func (c *Client) Edit(ctx context.Context, board, task string, change teamboard.TextChange) (k teamboard.Task, err error) {
	err = c.send(ctx, http.MethodPatch, "/"+board+"/tasks/"+task, change, &k)
	return k, err
}

// Withdraw takes a task from a board.
func (c *Client) Withdraw(ctx context.Context, board, task string) error {
	return c.send(ctx, http.MethodDelete, "/"+board+"/tasks/"+task, nil, nil)
}

// Own does something about who carries a task.
func (c *Client) Own(ctx context.Context, board, task string, change teamboard.OwnerChange) (k teamboard.Task, err error) {
	err = c.send(ctx, http.MethodPost, "/"+board+"/tasks/"+task+"/owner", change, &k)
	return k, err
}

// Say puts a message on a task.
func (c *Client) Say(ctx context.Context, board, task, text string) error {
	return c.send(ctx, http.MethodPost, "/"+board+"/tasks/"+task+"/messages", teamboard.Message{Text: text}, nil)
}

// Move puts a task of the backlog behind another one, or first when after is empty.
func (c *Client) Move(ctx context.Context, board, task, after string) error {
	return c.send(ctx, http.MethodPost, "/"+board+"/tasks/"+task+"/move", teamboard.Place{After: after}, nil)
}

// Report says how a task stands that this computer works on.
func (c *Client) Report(ctx context.Context, board, task string, stands teamboard.Standing) error {
	return c.send(ctx, http.MethodPut, "/"+board+"/tasks/"+task+"/status", stands, nil)
}

// KeepFile gives a board a file under the ID that it has here.
func (c *Client) KeepFile(ctx context.Context, board string, id uuid.UUID, name string, content []byte) (f teamboard.File, err error) {
	about := url.Values{"id": {id.String()}, "name": {name}}
	err = c.ask(func(server joining.Server, token string) error {
		return server.SendFile(ctx, root+"/"+board+"/files?"+about.Encode(), token, content, &f)
	})
	return f, err
}

// OpenFile returns a file of a board, with its name.
func (c *Client) OpenFile(ctx context.Context, board string, id uuid.UUID) (name string, content []byte, err error) {
	err = c.ask(func(server joining.Server, token string) error {
		var err error
		name, content, err = server.FetchFile(ctx, root+"/"+board+"/files/"+id.String(), token)
		return err
	})
	return name, content, err
}

// PutProject makes a project of a board, or changes one.
func (c *Client) PutProject(ctx context.Context, board string, p teamboard.Project) (put teamboard.Project, err error) {
	err = c.send(ctx, http.MethodPut, "/"+board+"/projects", p, &put)
	return put, err
}

// HandOn gives a project another lead.
func (c *Client) HandOn(ctx context.Context, board, project string, to teamboard.NewLead) error {
	return c.send(ctx, http.MethodPost, "/"+board+"/projects/"+url.PathEscape(project)+"/lead", to, nil)
}

// Notes names the notes of a board.
func (c *Client) Notes(ctx context.Context, board string) ([]teamboard.NoteVersion, error) {
	var all teamboard.NoteVersions
	err := c.send(ctx, http.MethodGet, "/"+board+"/notes", nil, &all)
	return all.Notes, err
}

// Note returns a note of a board.
func (c *Client) Note(ctx context.Context, board, id string) (n teamboard.Note, err error) {
	err = c.send(ctx, http.MethodGet, "/"+board+"/notes/"+id, nil, &n)
	return n, err
}

// PutNote shares a note on a board, or changes what one says.
func (c *Client) PutNote(ctx context.Context, board, id string, change teamboard.NoteChange) (n teamboard.Note, err error) {
	err = c.send(ctx, http.MethodPut, "/"+board+"/notes/"+id, change, &n)
	return n, err
}

// TakeNoteBack ends that a note is shared.
func (c *Client) TakeNoteBack(ctx context.Context, board, id string) error {
	return c.send(ctx, http.MethodDelete, "/"+board+"/notes/"+id, nil, nil)
}

// A KeyError says that the key of a board could not be put into a repository, because its
// host is away or does not let the person write there.
type KeyError struct {
	Repository string
	Err        error
}

func (e *KeyError) Error() string {
	return fmt.Sprintf("the key of a board cannot be put into %s: %v", e.Repository, e.Err)
}

func (e *KeyError) Unwrap() error { return e.Err }

// Share makes a board of repositories, each with the folder that it is checked out in, and
// returns its ID. Without a key in all of them there is no board.
func (c *Client) Share(ctx context.Context, name string, folders map[string]string) (string, error) {
	id := uuid.NewString()
	keys, err := c.putKeys(ctx, id, folders)
	if err == nil {
		err = c.send(ctx, http.MethodPost, "", teamboard.NewBoard{ID: id, Name: name, Keys: keys}, nil)
	}
	if err != nil {
		c.removeKeys(context.WithoutCancel(ctx), id, folders)
		return "", err
	}
	return id, nil
}

// Change gives a board another name or another owner.
func (c *Client) Change(ctx context.Context, board string, change teamboard.BoardChange) error {
	return c.send(ctx, http.MethodPatch, "/"+board, change, nil)
}

// Renew gives a board new keys. When this ends half way, the next time makes all of them
// again: the server goes by the last ones that it was told.
func (c *Client) Renew(ctx context.Context, board string, folders map[string]string) error {
	keys, err := c.putKeys(ctx, board, folders)
	if err != nil {
		return err
	}
	return c.send(ctx, http.MethodPut, "/"+board+"/keys", teamboard.NewKeys{Keys: keys}, nil)
}

// TakeDown removes a board from the server, and its keys.
func (c *Client) TakeDown(ctx context.Context, board string, folders map[string]string) error {
	if err := c.send(ctx, http.MethodDelete, "/"+board, nil, nil); err != nil {
		return err
	}
	c.removeKeys(ctx, board, folders)
	return nil
}

func (c *Client) putKeys(ctx context.Context, board string, folders map[string]string) (map[string]string, error) {
	keys := map[string]string{}
	for repository, folder := range folders {
		repo := c.code.Repository(folder)
		found, err := boardkey.Find(ctx, repo)
		if err == nil {
			keys[repository], err = boardkey.Put(ctx, repo, board, found.Boards[board])
		}
		if err != nil {
			return nil, &KeyError{repository, err}
		}
	}
	return keys, nil
}

// removeKeys takes the keys of a board away that is not at the server. One that stays
// opens nothing, so it is only noted.
func (c *Client) removeKeys(ctx context.Context, board string, folders map[string]string) {
	for repository, folder := range folders {
		repo := c.code.Repository(folder)
		found, err := boardkey.Find(ctx, repo)
		if key := found.Boards[board]; err == nil && key != "" {
			err = repo.RemoveKey(ctx, board, key)
		}
		if err != nil {
			logger.Main.WarnContext(ctx, "the key of a board that is gone stays in a repository, where it opens nothing", "repository", repository, "error", err)
		}
	}
}
