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
	"strconv"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/teamboard"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// A Client asks the server that this computer has joined. Its methods fail with
// [ErrNoServer] while there is none, with [ErrOld], with [joining.ErrGone] when the computer is no longer
// connected there, with a [joining.Refusal], or because the server cannot be reached.
type Client struct {
	at func() (server joining.Server, token string, joined bool)
}

// ErrNoServer says that this computer has joined no server.
var ErrNoServer = errors.New("this computer has not joined a server")

// ErrOld says that the server is of a version from before teams shared boards.
var ErrOld = errors.New("the server knows no boards of a team")

// New returns a client of the server that at returns each time.
func New(at func() (server joining.Server, token string, joined bool)) *Client { return &Client{at} }

// While returns a client that has a server only as long as in says so, such as while it is
// that of a certain organization.
func (c *Client) While(in func() bool) *Client {
	return New(func() (joining.Server, string, bool) {
		if !in() {
			return "", "", false
		}
		return c.at()
	})
}

const root = "/api/edge/boards"

func (c *Client) send(ctx context.Context, method, path string, body, into any) error {
	server, token, joined := c.at()
	if !joined {
		return ErrNoServer
	}
	err := server.Send(ctx, method, root+path, token, body, into)
	if errors.Is(err, joining.ErrNoSignIn) { // which is what it says of any address that it does not have
		return ErrOld
	}
	return err
}

// Pass makes a request about boards for a page that reads the answer itself. The path is
// what comes behind /api/edge/boards.
func (c *Client) Pass(ctx context.Context, method, path string, body []byte) (status int, answer []byte, err error) {
	server, token, joined := c.at()
	if !joined {
		return 0, nil, ErrNoServer
	}
	return server.Pass(ctx, method, root+path, token, body)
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
	keys, err := putKeys(ctx, id, folders)
	if err == nil {
		err = c.send(ctx, http.MethodPost, "", teamboard.NewBoard{ID: id, Name: name, Keys: keys}, nil)
	}
	if err != nil {
		removeKeys(context.WithoutCancel(ctx), id, folders)
		return "", err
	}
	return id, nil
}

// Renew gives a board new keys. When this ends half way, the next time makes all of them
// again: the server goes by the last ones that it was told.
func (c *Client) Renew(ctx context.Context, board string, folders map[string]string) error {
	keys, err := putKeys(ctx, board, folders)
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
	removeKeys(ctx, board, folders)
	return nil
}

func putKeys(ctx context.Context, board string, folders map[string]string) (map[string]string, error) {
	keys := map[string]string{}
	for repository, folder := range folders {
		found, err := boardkey.Find(ctx, folder)
		if err == nil {
			keys[repository], err = boardkey.Put(ctx, folder, board, found.Boards[board])
		}
		if err != nil {
			return nil, &KeyError{repository, err}
		}
	}
	return keys, nil
}

// removeKeys takes the keys of a board away that is not at the server. One that stays
// opens nothing, so it is only noted.
func removeKeys(ctx context.Context, board string, folders map[string]string) {
	for repository, folder := range folders {
		found, err := boardkey.Find(ctx, folder)
		if key := found.Boards[board]; err == nil && key != "" {
			err = boardkey.Remove(ctx, folder, board, key)
		}
		if err != nil {
			logger.Main.WarnContext(ctx, "the key of a board that is gone stays in a repository, where it opens nothing", "repository", repository, "error", err)
		}
	}
}
