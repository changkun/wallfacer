// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/handler"
)

// endpoint is what stands behind one route of apicontract.Routes: its handler
// and what a request needs to reach it.
type endpoint struct {
	serve http.HandlerFunc
	// bodyLimit is how many bytes the request may carry, where
	// handler.BodyLimitDefault does not fit.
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
	next = handler.MaxBytesMiddleware(cmp.Or(e.bodyLimit, handler.BodyLimitDefault))(next)
	if !e.withoutStore {
		next = h.RequireStoreMiddleware(next)
	}
	if e.principal {
		next = h.RequirePrincipalMiddleware(next)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The policy of the console allows the scripts of this server. A file
		// of the workspace is an answer of it too, and is text.
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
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
		"TaskBoardManifest": {serve: h.WithTask(h.TaskBoardManifest)},

		// File listing.
		"GetFiles": {serve: h.GetFiles},

		// Server configuration.
		"GetConfig":        {serve: h.GetConfig, withoutStore: true},
		"UpdateConfig":     {serve: h.UpdateConfig, withoutStore: true},
		"BrowseWorkspaces": {serve: h.BrowseWorkspaces, withoutStore: true},
		"PickFolder":       {serve: h.PickFolder, withoutStore: true},
		"MkdirWorkspace":   {serve: h.MkdirWorkspace, withoutStore: true},
		"RenameWorkspace":  {serve: h.RenameWorkspace, withoutStore: true},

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
		"SpecTransition":            {serve: h.SpecTransition},
		"StaleCandidates":           {serve: h.StaleCandidates},
		"DismissAllStaleCandidates": {serve: h.DismissAllStaleCandidates},

		// Spec comments. They need a sign-in everywhere: they serve what other
		// people wrote, from a relay that holds it whoever asks, so the console
		// hiding them is not enough.
		"ListSpecComments":   {serve: h.ListSpecComments, principal: true},
		"SubmitSpecComment":  {serve: h.SubmitSpecComment, principal: true},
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

		"ListDefinitionProblems": {serve: h.ListDefinitionProblems},

		// Routines.
		"ListRoutines":          {serve: h.ListRoutines},
		"CreateRoutine":         {serve: h.CreateRoutine},
		"UpdateRoutine":         {serve: h.UpdateRoutine},
		"UpdateRoutineSchedule": {serve: h.UpdateRoutineSchedule},
		"TriggerRoutine":        {serve: h.TriggerRoutine},

		// Artifacts. Without a workspace there are none.
		"ListArtifacts": {serve: h.ListArtifacts, withoutStore: true},

		// The docs, which are embedded.
		"ListDocs":      {serve: docs.ListDocs, withoutStore: true},
		"GetDoc":        {serve: docs.GetDoc, withoutStore: true},
		"SearchDocs":    {serve: docs.SearchDocs, withoutStore: true},
		"ServeDocAsset": {serve: docs.ServeDocAsset, withoutStore: true},

		// The terminal opens in the temporary directory when no workspace is open.
		"HandleTerminalWS": {serve: h.HandleTerminalWS, withoutStore: true},

		// The agent session and its messages.
		"GetAgentSessionStatus": {serve: h.GetAgentSessionStatus},
		"StartAgentSession":     {serve: h.StartAgentSession},
		"StopAgentSession":      {serve: h.StopAgentSession},
		"GetAgentMessages":      {serve: h.GetAgentMessages},
		"SendAgentMessage":      {serve: h.SendAgentMessage},
		"ClearAgentMessages":    {serve: h.ClearAgentMessages},
		"StreamAgentMessages":   {serve: h.StreamAgentMessages},
		"InterruptAgentMessage": {serve: h.InterruptAgentMessage},
		"UndoPlanningRound":     {serve: h.UndoPlanningRound},
		"GetAgentCommands":      {serve: h.GetAgentCommands},
		"UpdateTaskPromptTool":  {serve: h.UpdateTaskPromptTool},

		// The list of agent sessions.
		"ListAgentSessions":  {serve: h.ListAgentSessions},
		"CreateAgentSession": {serve: h.CreateAgentSession},
		"PatchAgentSession":  {serve: h.PatchAgentSession},
		"DeleteAgentSession": {serve: h.DeleteAgentSession},

		// Environment configuration.
		"GetEnvConfig":    {serve: h.GetEnvConfig, withoutStore: true},
		"UpdateEnvConfig": {serve: h.UpdateEnvConfig, withoutStore: true},
		"TestSandbox":     {serve: h.TestSandbox, withoutStore: true},

		// System prompt templates.
		"ListSystemPrompts":  {serve: h.ListSystemPrompts},
		"GetSystemPrompt":    {serve: h.GetSystemPrompt},
		"UpdateSystemPrompt": {serve: h.UpdateSystemPrompt},
		"DeleteSystemPrompt": {serve: h.DeleteSystemPrompt},

		// Whiteboard.
		"GetWhiteboard": {serve: h.GetWhiteboard},
		"PutWhiteboard": {serve: h.PutWhiteboard, bodyLimit: handler.BodyLimitWhiteboard},

		// File explorer.
		"ExplorerTree":        {serve: h.ExplorerTree},
		"ExplorerStream":      {serve: h.ExplorerStream},
		"ExplorerReadFile":    {serve: h.ExplorerReadFile},
		"ExplorerWriteFile":   {serve: h.ExplorerWriteFile, bodyLimit: handler.BodyLimitFile},
		"ExplorerFileStream":  {serve: h.ExplorerFileStream},
		"ExplorerTaskPrompts": {serve: h.ExplorerTaskPrompts},

		// Git workspace operations.
		"GitStatus":        {serve: h.GitStatus, withoutStore: true},
		"GitStatusStream":  {serve: h.GitStatusStream, withoutStore: true},
		"GitPush":          {serve: h.GitPush},
		"GitSyncWorkspace": {serve: h.GitSyncWorkspace},
		"GitRebaseOnMain":  {serve: h.GitRebaseOnMain},
		"GitBranches":      {serve: h.GitBranches},
		"GitCheckout":      {serve: h.GitCheckout},
		"GitCreateBranch":  {serve: h.GitCreateBranch},
		"OpenFolder":       {serve: h.OpenFolder},

		// Usage & statistics.
		"GetUsageStats": {serve: h.GetUsageStats},
		"GetStats":      {serve: h.GetStats},

		// All tasks.
		"ListTasks":                {serve: h.ListTasks},
		"StreamTasks":              {serve: h.StreamTasks, withoutStore: true},
		"CreateTask":               {serve: h.CreateTask},
		"BatchCreateTasks":         {serve: h.BatchCreateTasks},
		"GenerateMissingTitles":    {serve: h.GenerateMissingTitles},
		"GenerateMissingOversight": {serve: h.GenerateMissingOversight},
		"SearchTasks":              {serve: h.SearchTasks},
		"ArchiveAllDone":           {serve: h.ArchiveAllDone},
		"UnarchiveTasks":           {serve: h.UnarchiveTasks},
		"ListSummaries":            {serve: h.ListSummaries},
		"ListDeletedTasks":         {serve: h.ListDeletedTasks},
		"ListTasksBehind":          {serve: h.ListTasksBehind},
		"ListTaskPulls":            {serve: h.ListTaskPulls},

		// One task.
		"GetTask":    {serve: h.WithTask(h.GetTask)},
		"MoveTask":   {serve: h.WithTask(h.MoveTask)},
		"UpdateTask": {serve: h.WithTask(h.UpdateTask)},
		"DeleteTask": {serve: h.WithTask(h.DeleteTask)},
		"GetEvents":  {serve: h.WithTask(h.GetEvents)},
		// Feedback needs a sign-in in cloud mode only. A local run belongs to its
		// one user, who can create and start tasks without an account and must be
		// able to answer them.
		"SubmitFeedback":   {serve: h.WithTask(h.SubmitFeedback), bodyLimit: handler.BodyLimitFeedback, principal: cloudMode},
		"CompleteTask":     {serve: h.WithTask(h.CompleteTask)},
		"ResumeTask":       {serve: h.WithTask(h.ResumeTask)},
		"SyncTask":         {serve: h.WithTask(h.SyncTask)},
		"TestTask":         {serve: h.WithTask(h.TestTask)},
		"ReviewTask":       {serve: h.WithTask(h.ReviewTask)},
		"ReviewTranscript": {serve: h.WithTask(h.ReviewTranscript)},
		"TaskTrace":        {serve: h.WithTask(h.TaskTrace)},

		"TaskCommits":   {serve: h.WithTask(h.TaskCommits)},
		"TaskDiff":      {serve: h.WithTask(h.TaskDiff)},
		"TaskPRStatus":  {serve: h.WithTask(h.TaskPRStatus)},
		"CreateTaskPR":  {serve: h.WithTask(h.CreateTaskPR)},
		"TaskPRComment": {serve: h.WithTask(h.TaskPRComment)},
		"StreamLogs":    {serve: h.WithTask(h.StreamLogs)},
		"GetTurnUsage":  {serve: h.WithTask(h.GetTurnUsage)},

		"ServeOutput": {serve: h.WithTask(func(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
			h.ServeOutput(w, r, id, r.PathValue("filename"))
		})},

		// Task span / oversight analytics.
		"GetTaskSpans": {serve: h.WithTask(h.GetTaskSpans)},
		"GetOversight": {serve: h.WithTask(h.GetOversight)},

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
