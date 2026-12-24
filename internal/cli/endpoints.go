// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"net/http"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/handler"
)

// endpoint is what stands behind one route of apicontract.Routes: its handler
// and what a request needs to reach it.
type endpoint struct {
	serve http.HandlerFunc
	// bodyLimit is how many bytes the request may carry; 0 sets no limit.
	bodyLimit int64
	// withoutStore lets the route answer while no workspace is open.
	withoutStore bool
	// principal asks for a signed-in caller where sign-in is configured, which
	// it is by default in a local run too.
	principal bool
	// superadmin asks for a platform administrator.
	superadmin bool
}

// guarded returns the handler behind its checks. The sign-in is asked for
// first, then the workspace.
func (e endpoint) guarded(h *handler.Handler) http.Handler {
	var next http.Handler = e.serve
	if e.superadmin {
		next = auth.RequireSuperadmin(next)
	}
	if e.bodyLimit > 0 {
		next = handler.MaxBytesMiddleware(e.bodyLimit)(next)
	}
	if !e.withoutStore {
		next = h.RequireStoreMiddleware(next)
	}
	if e.principal {
		next = h.RequirePrincipalMiddleware(next)
	}
	return next
}

// withID gives fn the task id of the address, and refuses one that is not an
// id.
func withID(fn func(http.ResponseWriter, *http.Request, uuid.UUID)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if id, ok := httpjson.PathUUID(w, r, "id"); ok {
			fn(w, r, id)
		}
	}
}

// endpoints returns the endpoint of every route in apicontract.Routes by the
// route's name.
func endpoints(h *handler.Handler, docs *handler.Docs, cloudMode bool) map[string]endpoint {
	return map[string]endpoint{
		// Administration. A server without sign-in has nobody to tell apart.
		"RebuildIndex": {serve: h.RebuildIndex, superadmin: h.HasAuth()},

		// Debug & monitoring.
		"Health":            {serve: h.Health},
		"GetSpanStats":      {serve: h.GetSpanStats},
		"GetRuntimeStatus":  {serve: h.GetRuntimeStatus},
		"BoardManifest":     {serve: h.BoardManifest},
		"TaskBoardManifest": {serve: withID(h.TaskBoardManifest)},

		// File listing.
		"GetFiles": {serve: h.GetFiles},

		// Server configuration.
		"GetConfig":        {serve: h.GetConfig, withoutStore: true},
		"UpdateConfig":     {serve: h.UpdateConfig, bodyLimit: handler.BodyLimitDefault, withoutStore: true},
		"BrowseWorkspaces": {serve: h.BrowseWorkspaces, withoutStore: true},
		"PickFolder":       {serve: h.PickFolder, withoutStore: true},
		"MkdirWorkspace":   {serve: h.MkdirWorkspace, bodyLimit: handler.BodyLimitDefault, withoutStore: true},
		"RenameWorkspace":  {serve: h.RenameWorkspace, bodyLimit: handler.BodyLimitDefault, withoutStore: true},

		// Workspace management. The picker lists, creates and opens workspaces
		// before one is open.
		"ListWorkspaces":    {serve: h.ListWorkspaces, withoutStore: true},
		"CreateWorkspace":   {serve: h.CreateWorkspace, withoutStore: true},
		"UpdateWorkspace":   {serve: h.UpdateWorkspace, withoutStore: true},
		"DeleteWorkspace":   {serve: h.DeleteWorkspace, withoutStore: true},
		"ActivateWorkspace": {serve: h.ActivateWorkspace, withoutStore: true},

		// Spec tree.
		"GetSpecTree":               {serve: h.GetSpecTree},
		"SpecTreeStream":            {serve: h.SpecTreeStream},
		"GetGraph":                  {serve: h.GetGraph},
		"SpecTransition":            {serve: h.SpecTransition, bodyLimit: handler.BodyLimitDefault},
		"StaleCandidates":           {serve: h.StaleCandidates},
		"DismissAllStaleCandidates": {serve: h.DismissAllStaleCandidates},

		// Spec comments. They need a sign-in everywhere: they serve what other
		// people wrote, from a relay that holds it whoever asks, so the console
		// hiding them is not enough.
		"ListSpecComments":   {serve: h.ListSpecComments, principal: true},
		"SubmitSpecComment":  {serve: h.SubmitSpecComment, bodyLimit: handler.BodyLimitDefault, principal: true},
		"StreamSpecComments": {serve: h.StreamSpecComments, principal: true},

		// Connection to the coordinator.
		"GetCoordinationStatus": {serve: h.GetCoordinationStatus},
		"SetCoordinationOptIn":  {serve: h.SetCoordinationOptIn},

		// Agents catalog.
		"ListAgents":  {serve: h.ListAgents},
		"GetAgent":    {serve: h.GetAgent},
		"CreateAgent": {serve: h.CreateAgent},
		"UpdateAgent": {serve: h.UpdateAgent},
		"DeleteAgent": {serve: h.DeleteAgent},

		// Flows catalog.
		"ListFlows":  {serve: h.ListFlows},
		"GetFlow":    {serve: h.GetFlow},
		"CreateFlow": {serve: h.CreateFlow},
		"UpdateFlow": {serve: h.UpdateFlow},
		"DeleteFlow": {serve: h.DeleteFlow},

		// Routines.
		"ListRoutines":          {serve: h.ListRoutines},
		"CreateRoutine":         {serve: h.CreateRoutine, bodyLimit: handler.BodyLimitDefault},
		"UpdateRoutineSchedule": {serve: h.UpdateRoutineSchedule, bodyLimit: handler.BodyLimitDefault},
		"TriggerRoutine":        {serve: h.TriggerRoutine, bodyLimit: handler.BodyLimitDefault},

		// Without a workspace there are no artifacts, and the docs are embedded.
		"ListArtifacts": {serve: h.ListArtifacts, withoutStore: true},
		"ServeArtifact": {serve: h.ServeArtifact, withoutStore: true},
		"ServeDocAsset": {serve: docs.ServeDocAsset, withoutStore: true},

		// The terminal opens in the temporary directory when no workspace is open.
		"HandleTerminalWS": {serve: h.HandleTerminalWS, withoutStore: true},

		// The agent session and its messages.
		"GetAgentSessionStatus": {serve: h.GetAgentSessionStatus},
		"StartAgentSession":     {serve: h.StartAgentSession, bodyLimit: handler.BodyLimitDefault},
		"StopAgentSession":      {serve: h.StopAgentSession},
		"GetAgentMessages":      {serve: h.GetAgentMessages},
		"SendAgentMessage":      {serve: h.SendAgentMessage, bodyLimit: handler.BodyLimitDefault},
		"ClearAgentMessages":    {serve: h.ClearAgentMessages},
		"StreamAgentMessages":   {serve: h.StreamAgentMessages},
		"InterruptAgentMessage": {serve: h.InterruptAgentMessage, bodyLimit: handler.BodyLimitDefault},
		"UndoPlanningRound":     {serve: h.UndoPlanningRound, bodyLimit: handler.BodyLimitDefault},
		"GetAgentCommands":      {serve: h.GetAgentCommands},
		"UpdateTaskPromptTool":  {serve: h.UpdateTaskPromptTool},

		// The list of agent sessions.
		"ListAgentSessions":  {serve: h.ListAgentSessions},
		"CreateAgentSession": {serve: h.CreateAgentSession, bodyLimit: handler.BodyLimitDefault},
		"PatchAgentSession":  {serve: h.PatchAgentSession, bodyLimit: handler.BodyLimitDefault},
		"DeleteAgentSession": {serve: h.DeleteAgentSession},

		// Environment configuration.
		"GetEnvConfig":    {serve: h.GetEnvConfig, withoutStore: true},
		"UpdateEnvConfig": {serve: h.UpdateEnvConfig, bodyLimit: handler.BodyLimitDefault, withoutStore: true},
		"TestSandbox":     {serve: h.TestSandbox, bodyLimit: handler.BodyLimitDefault, withoutStore: true},

		// System prompt templates.
		"ListSystemPrompts":  {serve: h.ListSystemPrompts},
		"GetSystemPrompt":    {serve: h.GetSystemPrompt},
		"UpdateSystemPrompt": {serve: h.UpdateSystemPrompt, bodyLimit: handler.BodyLimitDefault},
		"DeleteSystemPrompt": {serve: h.DeleteSystemPrompt},

		// Whiteboard.
		"GetWhiteboard": {serve: h.GetWhiteboard},
		"PutWhiteboard": {serve: h.PutWhiteboard, bodyLimit: handler.BodyLimitWhiteboard},

		// File explorer.
		"ExplorerTree":        {serve: h.ExplorerTree},
		"ExplorerStream":      {serve: h.ExplorerStream},
		"ExplorerReadFile":    {serve: h.ExplorerReadFile},
		"ExplorerWriteFile":   {serve: h.ExplorerWriteFile},
		"ExplorerFileStream":  {serve: h.ExplorerFileStream},
		"ExplorerTaskPrompts": {serve: h.ExplorerTaskPrompts},

		// Git workspace operations.
		"GitStatus":        {serve: h.GitStatus, withoutStore: true},
		"GitStatusStream":  {serve: h.GitStatusStream, withoutStore: true},
		"GitPush":          {serve: h.GitPush, bodyLimit: handler.BodyLimitDefault},
		"GitSyncWorkspace": {serve: h.GitSyncWorkspace, bodyLimit: handler.BodyLimitDefault},
		"GitRebaseOnMain":  {serve: h.GitRebaseOnMain, bodyLimit: handler.BodyLimitDefault},
		"GitBranches":      {serve: h.GitBranches},
		"GitCheckout":      {serve: h.GitCheckout, bodyLimit: handler.BodyLimitDefault},
		"GitCreateBranch":  {serve: h.GitCreateBranch, bodyLimit: handler.BodyLimitDefault},
		"OpenFolder":       {serve: h.OpenFolder, bodyLimit: handler.BodyLimitDefault},

		// Usage & statistics.
		"GetUsageStats": {serve: h.GetUsageStats},
		"GetStats":      {serve: h.GetStats},

		// All tasks.
		"ListTasks":                {serve: h.ListTasks},
		"StreamTasks":              {serve: h.StreamTasks},
		"CreateTask":               {serve: h.CreateTask, bodyLimit: handler.BodyLimitDefault},
		"BatchCreateTasks":         {serve: h.BatchCreateTasks, bodyLimit: handler.BodyLimitDefault},
		"GenerateMissingTitles":    {serve: h.GenerateMissingTitles, bodyLimit: handler.BodyLimitDefault},
		"GenerateMissingOversight": {serve: h.GenerateMissingOversight, bodyLimit: handler.BodyLimitDefault},
		"SearchTasks":              {serve: h.SearchTasks},
		"ArchiveAllDone":           {serve: h.ArchiveAllDone, bodyLimit: handler.BodyLimitDefault},
		"ListSummaries":            {serve: h.ListSummaries},
		"ListDeletedTasks":         {serve: h.ListDeletedTasks},

		// One task.
		"UpdateTask": {serve: withID(h.UpdateTask), bodyLimit: handler.BodyLimitDefault},
		"DeleteTask": {serve: withID(h.DeleteTask), bodyLimit: handler.BodyLimitDefault},
		"GetEvents":  {serve: withID(h.GetEvents)},
		// Feedback needs a sign-in in cloud mode only. A local run belongs to its
		// one user, who can create and start tasks without an account and must be
		// able to answer them.
		"SubmitFeedback":   {serve: withID(h.SubmitFeedback), bodyLimit: handler.BodyLimitFeedback, principal: cloudMode},
		"CompleteTask":     {serve: withID(h.CompleteTask), bodyLimit: handler.BodyLimitDefault},
		"ResumeTask":       {serve: withID(h.ResumeTask), bodyLimit: handler.BodyLimitDefault},
		"SyncTask":         {serve: withID(h.SyncTask)},
		"TestTask":         {serve: withID(h.TestTask), bodyLimit: handler.BodyLimitDefault},
		"ReviewTask":       {serve: withID(h.ReviewTask), bodyLimit: handler.BodyLimitDefault},
		"ReviewTranscript": {serve: withID(h.ReviewTranscript)},
		"TaskTrace":        {serve: withID(h.TaskTrace)},

		"TaskCommits":   {serve: withID(h.TaskCommits)},
		"TaskDiff":      {serve: withID(h.TaskDiff)},
		"TaskPRStatus":  {serve: withID(h.TaskPRStatus)},
		"CreateTaskPR":  {serve: withID(h.CreateTaskPR)},
		"TaskPRComment": {serve: withID(h.TaskPRComment)},
		"StreamLogs":    {serve: withID(h.StreamLogs)},
		"GetTurnUsage":  {serve: withID(h.GetTurnUsage)},

		"ServeOutput": {serve: func(w http.ResponseWriter, r *http.Request) {
			id, err := uuid.Parse(r.PathValue("id"))
			if err != nil {
				http.Error(w, "invalid task id", http.StatusBadRequest)
				return
			}
			h.ServeOutput(w, r, id, r.PathValue("filename"))
		}},

		// Task span / oversight analytics.
		"GetTaskSpans": {serve: withID(h.GetTaskSpans)},
		"GetOversight": {serve: withID(h.GetOversight)},

		// Sign-in to the agents' own accounts.
		"StartOAuth":  {serve: h.StartOAuth},
		"OAuthStatus": {serve: h.OAuthStatus},
		"CancelOAuth": {serve: h.CancelOAuth},

		// Sign-in at latere.ai.
		"Login":        {serve: h.Login},
		"Callback":     {serve: h.Callback},
		"Logout":       {serve: h.Logout},
		"LogoutNotify": {serve: h.LogoutNotify},
		"AuthMe":       {serve: h.AuthMe},
		"AuthOrgs":     {serve: h.AuthOrgs},
		"PatchAuthMe":  {serve: h.PatchAuthMe},
		"SwitchOrg":    {serve: h.SwitchOrg},

		// Sign-in with a device code (RFC 8628). In cloud mode it answers 503,
		// which tells the console to use the redirect sign-in.
		"AuthDeviceStart":  {serve: h.AuthDeviceStart},
		"AuthDevicePoll":   {serve: h.AuthDevicePoll},
		"AuthDeviceCancel": {serve: h.AuthDeviceCancel},

		// GitHub.
		"GitHubAuthStatus":     {serve: h.GitHubAuthStatus},
		"GitHubAuthConnect":    {serve: h.GitHubAuthConnect},
		"GitHubAuthDisconnect": {serve: h.GitHubAuthDisconnect},
		"GitHubCreatePull":     {serve: h.GitHubCreatePull},
		"GitHubCreateComment":  {serve: h.GitHubCreateComment},
	}
}
