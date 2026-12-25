// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/workspace"
)

// TestBuildMux_WorkspaceOfAnotherPerson asks every route that works in the open
// workspace, as somebody who may not see that workspace. None lets them in, and
// the owner is not refused. A new route that changes something has to be put
// into one of the two lists.
func TestBuildMux_WorkspaceOfAnotherPerson(t *testing.T) {
	dir, folder := t.TempDir(), t.TempDir()
	env := filepath.Join(dir, ".env")
	if err := os.WriteFile(env, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := workspace.NewManager(dir, filepath.Join(dir, "data"), env, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := m.Create("a secret project", []string{folder}, &workspace.Principal{Sub: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.SwitchByID(ws.ID); err != nil {
		t.Fatal(err)
	}
	s, _ := m.Store()
	r := runner.NewRunner(s, runner.RunnerConfig{EnvFile: env, WorktreesDir: filepath.Join(dir, "worktrees"), WorkspaceManager: m})
	t.Cleanup(r.Shutdown)
	h := handler.NewHandler(s, r, dir, []string{folder}, nil)
	t.Cleanup(h.Close)
	h.Board().SetAgentSession(agentsession.New(agentsession.Config{Fingerprint: ws.ID, ConfigDir: dir}))
	ask := asker(t, h)

	inFolder := `"workspace":` + strconv.Quote(folder)
	inWorkspace := map[string]string{ // the route and a request that would work
		"UpdateConfig":              `{"autotest":true}`,
		"CreateRoutine":             `{"prompt":"p","interval_minutes":60}`,
		"DismissAllStaleCandidates": `{}`,
		"SpecTransition":            `{"action":"archive","path":"specs/a.md"}`,
		"SendAgentMessage":          `{"message":"m"}`,
		"ClearAgentMessages":        ``,
		"InterruptAgentMessage":     ``,
		"UndoPlanningRound":         ``,
		"CreateAgentSession":        `{}`,
		"PutWhiteboard":             `{"elements":[]}`,
		"GetWhiteboard":             ``,
		"HandleTerminalWS":          ``,
		"GitPush":                   `{` + inFolder + `}`,
		"GitSyncWorkspace":          `{` + inFolder + `}`,
		"GitRebaseOnMain":           `{` + inFolder + `}`,
		"GitCheckout":               `{` + inFolder + `,"branch":"b"}`,
		"GitCreateBranch":           `{` + inFolder + `,"branch":"b"}`,
		"OpenFolder":                `{"path":` + strconv.Quote(folder) + `}`,
		"ExplorerWriteFile":         `{` + inFolder + `,"path":` + strconv.Quote(filepath.Join(folder, "a.txt")) + `,"content":"c"}`,
		"CreateTask":                `{"prompt":"p"}`,
		"BatchCreateTasks":          `{"tasks":[{"ref":"a","prompt":"p"}]}`,
	}
	if runtime.GOOS == "windows" { // nobody has a terminal there
		delete(inWorkspace, "HandleTerminalWS")
	}
	elsewhere := []string{
		// The tasks, routines and chats of others: TestBuildMux_TaskOfAnotherPerson.
		"UpdateRoutine", "UpdateRoutineSchedule", "TriggerRoutine", "UpdateTaskPromptTool", "PatchAgentSession", "DeleteAgentSession",
		// They do something with the tasks that the caller may see.
		"GenerateMissingTitles", "GenerateMissingOversight", "ArchiveAllDone", "UnarchiveTasks",
		// They change no workspace, or name the one they change.
		"PickFolder", "OpenFolderAsWorkspace", "CreateWorkspace", "UpdateWorkspace", "DeleteWorkspace", "ActivateWorkspace",
		// They belong to the server or to the person.
		"CreateAgent", "UpdateAgent", "DeleteAgent", "CreateFlow", "UpdateFlow", "DeleteFlow", "SubmitSpecComment",
		"SetCoordinationOptIn", "StartAgentSession", "StopAgentSession", "UpdateEnvConfig", "TestSandbox", "UpdateSystemPrompt", "DeleteSystemPrompt",
		"RebuildIndex", "StartOAuth", "CancelOAuth", "PatchAuthMe", "SwitchOrg", "AuthDeviceStart", "AuthDeviceCancel",
		"GitHubAuthConnect", "GitHubAuthDisconnect", "GitHubCreatePull", "GitHubCreateComment",
	}

	refused := func(answer string) bool {
		return strings.Contains(answer, `"workspace_hidden"`) || strings.Contains(answer, `folder_not_in_workspace"`)
	}
	for _, route := range apicontract.Routes {
		body, listed := inWorkspace[route.Name]
		if !listed {
			if route.Method != http.MethodGet && !strings.HasPrefix(route.Pattern, "/api/tasks/{id}") && !slices.Contains(elsewhere, route.Name) {
				t.Errorf("%s is in no list of this test", route.Name)
			}
			continue
		}
		// A request that names a folder is told that no open workspace has it.
		if w := ask("bob", route.Method, route.Pattern, body); !refused(w.Body.String()) {
			t.Errorf("%s answers somebody who may not see the workspace with %d %s", route.Name, w.Code, w.Body)
		}
		if route.Name == "OpenFolder" { // it would open a window
			continue
		}
		if w := ask("alice", route.Method, route.Pattern, body); refused(w.Body.String()) {
			t.Errorf("%s refuses the owner with %d %s", route.Name, w.Code, w.Body)
		}
	}
}
