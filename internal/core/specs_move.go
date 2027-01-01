// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/specplace"
	"latere.ai/x/wallfacer/internal/workspace"
)

// SpecsPlace is where the specs of a repository are.
//
//ts:export SpecsPlace
type SpecsPlace struct {
	Folder string `json:"folder"` // from the repository on, and empty for specs in the app
	Dir    string `json:"dir"`    // the directory with the files, which need not be there
	Kept   int    `json:"kept"`   // how many specs are in the app, and 1 when it has only a roadmap
	// Found is set when the repository has a folder with specs that nobody sees, because its
	// specs in the app count.
	Found bool `json:"found,omitzero"`
}

// specsOf says for each repository of a workspace where its specs are.
func (a *App) specsOf(ws workspace.Workspace) map[string]SpecsPlace {
	keeper, all := a.Workspaces.Specs(), make(map[string]SpecsPlace, len(ws.Folders))
	for _, folder := range ws.Folders {
		choices := ws.SpecsChoices(folder)
		place := keeper.Of(folder, choices)
		within, _ := place.Within()
		inApp := keeper.InApp(folder)
		kept := inApp.Count()
		if kept == 0 && inApp.HasFiles() {
			kept = 1
		}
		all[folder] = SpecsPlace{
			Folder: within, Dir: place.Dir, Kept: kept,
			Found: place.Outside() && choices.Own == nil && spec.In(a.place, folder, spec.Usual).HasFiles(),
		}
	}
	return all
}

// ErrSpecsKept is returned for the choice of a folder that would hide the specs in the app.
var ErrSpecsKept = errors.New("the repository has specs in the app")

// CheckSpecsShown returns ErrSpecsKept when the choices for single repositories hide specs in
// the app. before are those that were stored.
func (a *App) CheckSpecsShown(before, now map[string]specplace.Choice) error {
	for folder, choice := range now {
		if choice.Folder != "" && choice != before[folder] && a.Workspaces.Specs().InApp(folder).HasFiles() {
			return ErrSpecsKept
		}
	}
	return nil
}

// ErrChatRuns is returned while an agent answers a chat that can write specs of a repository.
var ErrChatRuns = errors.New("an agent answers a chat")

// RelocateSpecs moves the specs of a repository while no agent can write one, and shares them where
// the work of the workspace is pushed.
func (a *App) RelocateSpecs(ctx context.Context, id, repository string, to specplace.Choice) error {
	b, leave, err := a.OpenBoard(id)
	if err != nil {
		return err
	}
	defer leave()
	resume, err := a.holdChats(repository)
	if err != nil {
		return err
	}
	defer resume()
	place := spec.In(a.place, repository, to.Folder)
	defer b.SharesSpecs(ctx, []spec.Place{place})()
	_, err = spec.Move(context.WithoutCancel(ctx), a.Workspaces.Specs().InApp(repository), place, func() error {
		return a.Workspaces.KeepSpecsIn(repository, to)
	})
	return err
}

// holdChats keeps the agents of all open workspaces with a repository from answering, until
// resume is called. It fails with ErrChatRuns when one does.
func (a *App) holdChats(repository string) (resume func(), err error) {
	var resumes []func()
	resume = func() {
		for _, f := range resumes {
			f()
		}
	}
	a.eachBoard(func(b *Board) {
		if err != nil || !b.HasFolder(repository) {
			return
		}
		turn, free := b.Chats.Begin("")
		if !free {
			err = ErrChatRuns
			return
		}
		resumes = append(resumes, func() {
			turn.End()
			b.AnswerNextMessage()
		})
	})
	if err != nil {
		resume()
		return nil, err
	}
	return resume, nil
}
