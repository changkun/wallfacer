// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package workspacetest sets up workspaces for the tests of other packages.
package workspacetest

import (
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace"
)

// ID is the id of the workspace of [One].
const ID = "one"

// DataKey names the folders with the data of the workspace of [One].
const DataKey = "0123456789abcdef"

// Address is where the API has the workspace of [One] for somebody who is not
// signed in.
const Address = "/api/o/local/w/" + ID

// Manager returns a manager that keeps its list in configDir and its tasks in the
// folder data there, as the server does, so that a second one goes on where the
// first has ended.
func Manager(t testing.TB, configDir string) *workspace.Manager {
	t.Helper()
	return workspace.NewManager(workspace.Config{
		Code:      computer.New(),
		ConfigDir: configDir,
		DataDir:   filepath.Join(configDir, "data"),
		OpenStore: func(dir string) (*store.Store, error) { return storetest.NewFileStore(t, dir) },
	})
}

// One returns a manager with one workspace, called [ID], which has these folders
// and whose tasks are those of s. The list in configDir is replaced.
func One(t testing.TB, configDir string, s *store.Store, folders ...string) *workspace.Manager {
	t.Helper()
	m := workspace.NewManager(workspace.Config{
		Code:      computer.New(),
		ConfigDir: configDir,
		DataDir:   filepath.Join(configDir, "data"),
		OpenStore: func(string) (*store.Store, error) { return s, nil },
	})
	if err := workspace.SaveGroups(configDir, []workspace.Workspace{{
		ID: ID, Folders: folders, DataKey: DataKey, Dormant: len(folders) == 0,
	}}); err != nil {
		t.Fatal(err)
	}
	return m
}
