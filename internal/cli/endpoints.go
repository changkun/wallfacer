// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/handler"
)

// endpoint is what stands behind one route of apicontract.Routes: its handler
// and what a request needs to reach it.
type endpoint struct {
	serve http.HandlerFunc
	// bodyLimit is how many bytes the request may carry, where
	// handler.BodyLimitDefault does not fit.
	bodyLimit int64
	// needsFolder refuses the request while no workspace is open that the caller
	// may see: it makes work run in the folders of one.
	needsFolder bool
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
		next = handler.RequireSuperadmin(next)
	}
	next = handler.MaxBytesMiddleware(cmp.Or(e.bodyLimit, handler.BodyLimitDefault))(next)
	if e.needsFolder {
		next = h.RequireFolderMiddleware(next)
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
// route's name. all has the routes themselves, once they are mounted.
func endpoints(h *handler.Handler, all http.Handler, docs *handler.Docs, cloudMode bool) map[string]endpoint {
	b := h.Board()
	return map[string]endpoint{
		// Administration. A server without sign-in has nobody to tell apart.
		"RebuildIndex": {serve: b.RebuildIndex, superadmin: h.HasAuth()},

		// Debug & monitoring.
		"Health":            {serve: h.Health},
		"GetSpanStats":      {serve: b.GetSpanStats},
		"GetRuntimeStatus":  {serve: h.GetRuntimeStatus},
		"BoardManifest":     {serve: h.BoardManifest},
		"TaskBoardManifest": {serve: h.WithTask(b.TaskBoardManifest)},

		// File listing.
		"GetFiles": {serve: b.GetFiles},

		// Server configuration.
		"GetConfig":             {serve: h.GetConfig},
		"UpdateConfig":          {serve: h.UpdateConfig},
		"PickFolder":            {serve: h.PickFolder},
		"OpenFolderAsWorkspace": {serve: h.OpenFolderAsWorkspace},

		// Workspace management.
		"ListWorkspaces":    {serve: h.ListWorkspaces},
		"CreateWorkspace":   {serve: h.CreateWorkspace},
		"UpdateWorkspace":   {serve: h.UpdateWorkspace},
		"DeleteWorkspace":   {serve: h.DeleteWorkspace},
		"ActivateWorkspace": {serve: h.ActivateWorkspace},

		// Spec tree.
		"GetSpecTree":               {serve: b.GetSpecTree},
		"SpecTreeStream":            {serve: b.SpecTreeStream},
		"GetGraph":                  {serve: b.GetGraph},
		"SpecTransition":            {serve: b.SpecTransition},
		"StaleCandidates":           {serve: b.StaleCandidates},
		"DismissAllStaleCandidates": {serve: b.DismissAllStaleCandidates},

		// Spec comments. They need a sign-in everywhere: they serve what other
		// people wrote, from a relay that holds it whoever asks, so the console
		// hiding them is not enough.
		"ListSpecComments":   {serve: b.ListSpecComments, principal: true},
		"SubmitSpecComment":  {serve: b.SubmitSpecComment, principal: true},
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
		"ListRoutines":          {serve: b.ListRoutines},
		"CreateRoutine":         {serve: b.CreateRoutine, needsFolder: true},
		"UpdateRoutine":         {serve: b.UpdateRoutine},
		"UpdateRoutineSchedule": {serve: b.UpdateRoutineSchedule},
		"TriggerRoutine":        {serve: b.TriggerRoutine, needsFolder: true},

		// Artifacts. Their files are not in the contract, see mountArtifacts.
		"ListArtifacts": {serve: b.ListArtifacts},

		// The docs, which are embedded.
		"ListDocs":      {serve: docs.ListDocs},
		"GetDoc":        {serve: docs.GetDoc},
		"SearchDocs":    {serve: docs.SearchDocs},
		"ServeDocAsset": {serve: docs.ServeDocAsset},

		// Every stream of a page in one connection.
		"OpenLive": {serve: handler.OpenLive(all)},

		// The terminal.
		"HandleTerminalWS": {serve: b.HandleTerminalWS},

		// The agent session and its messages.
		"GetAgentSessionStatus": {serve: b.GetAgentSessionStatus},
		"StartAgentSession":     {serve: b.StartAgentSession},
		"StopAgentSession":      {serve: b.StopAgentSession},
		"GetAgentMessages":      {serve: b.GetAgentMessages},
		"SendAgentMessage":      {serve: b.SendAgentMessage},
		"ClearAgentMessages":    {serve: b.ClearAgentMessages},
		"StreamAgentMessages":   {serve: b.StreamAgentMessages},
		"InterruptAgentMessage": {serve: b.InterruptAgentMessage},
		"UndoPlanningRound":     {serve: b.UndoPlanningRound},
		"GetAgentCommands":      {serve: h.GetAgentCommands},
		"UpdateTaskPromptTool":  {serve: b.UpdateTaskPromptTool},

		// The list of agent sessions.
		"ListAgentSessions":  {serve: b.ListAgentSessions},
		"CreateAgentSession": {serve: b.CreateAgentSession},
		"PatchAgentSession":  {serve: b.PatchAgentSession},
		"DeleteAgentSession": {serve: b.DeleteAgentSession},

		// Environment configuration.
		"GetEnvConfig":    {serve: h.GetEnvConfig},
		"UpdateEnvConfig": {serve: h.UpdateEnvConfig},
		"TestSandbox":     {serve: h.TestSandbox},

		// System prompt templates.
		"ListSystemPrompts":  {serve: h.ListSystemPrompts},
		"GetSystemPrompt":    {serve: h.GetSystemPrompt},
		"UpdateSystemPrompt": {serve: h.UpdateSystemPrompt},
		"DeleteSystemPrompt": {serve: h.DeleteSystemPrompt},

		// Whiteboard.
		"GetWhiteboard": {serve: b.GetWhiteboard},
		"PutWhiteboard": {serve: b.PutWhiteboard, bodyLimit: handler.BodyLimitWhiteboard},

		// File explorer.
		"ExplorerTree":        {serve: b.ExplorerTree},
		"ExplorerStream":      {serve: b.ExplorerStream},
		"ExplorerReadFile":    {serve: b.ExplorerReadFile},
		"ExplorerWriteFile":   {serve: b.ExplorerWriteFile, bodyLimit: handler.BodyLimitFile},
		"ExplorerFileStream":  {serve: b.ExplorerFileStream},
		"ExplorerTaskPrompts": {serve: b.ExplorerTaskPrompts},

		// Git workspace operations.
		"GitStatus":        {serve: b.GitStatus},
		"GitStatusStream":  {serve: b.GitStatusStream},
		"GitPush":          {serve: b.GitPush},
		"GitSyncWorkspace": {serve: b.GitSyncWorkspace},
		"GitRebaseOnMain":  {serve: b.GitRebaseOnMain},
		"GitBranches":      {serve: b.GitBranches},
		"GitCheckout":      {serve: b.GitCheckout},
		"GitCreateBranch":  {serve: b.GitCreateBranch},
		"OpenFolder":       {serve: b.OpenFolder},

		// Usage & statistics.
		"GetUsageStats": {serve: b.GetUsageStats},
		"GetStats":      {serve: b.GetStats},

		// All tasks.
		"ListTasks":                {serve: b.ListTasks},
		"StreamTasks":              {serve: b.StreamTasks},
		"CreateTask":               {serve: b.CreateTask, needsFolder: true},
		"BatchCreateTasks":         {serve: b.BatchCreateTasks, needsFolder: true},
		"GenerateMissingTitles":    {serve: b.GenerateMissingTitles},
		"GenerateMissingOversight": {serve: b.GenerateMissingOversight},
		"SearchTasks":              {serve: b.SearchTasks},
		"ArchiveAllDone":           {serve: b.ArchiveAllDone},
		"UnarchiveTasks":           {serve: b.UnarchiveTasks},
		"ListSummaries":            {serve: b.ListSummaries},
		"ListDeletedTasks":         {serve: b.ListDeletedTasks},
		"ListTasksBehind":          {serve: b.ListTasksBehind},
		"ListTaskPulls":            {serve: b.ListTaskPulls},

		// One task.
		"GetTask":    {serve: h.WithTask(b.GetTask)},
		"MoveTask":   {serve: h.WithTask(b.MoveTask)},
		"UpdateTask": {serve: h.WithTask(b.UpdateTask)},
		"DeleteTask": {serve: h.WithTask(b.DeleteTask)},
		"GetEvents":  {serve: h.WithTask(b.GetEvents)},
		// Feedback needs a sign-in in cloud mode only. A local run belongs to its
		// one user, who can create and start tasks without an account and must be
		// able to answer them.
		"SubmitFeedback":   {serve: h.WithTask(b.SubmitFeedback), bodyLimit: handler.BodyLimitFeedback, principal: cloudMode, needsFolder: true},
		"CompleteTask":     {serve: h.WithTask(b.CompleteTask)},
		"ResumeTask":       {serve: h.WithTask(b.ResumeTask), needsFolder: true},
		"SyncTask":         {serve: h.WithTask(b.SyncTask), needsFolder: true},
		"TestTask":         {serve: h.WithTask(b.TestTask), needsFolder: true},
		"ReviewTask":       {serve: h.WithTask(b.ReviewTask), needsFolder: true},
		"ReviewTranscript": {serve: h.WithTask(b.ReviewTranscript)},
		"TaskTrace":        {serve: h.WithTask(b.TaskTrace)},

		"TaskCommits":   {serve: h.WithTask(b.TaskCommits)},
		"TaskDiff":      {serve: h.WithTask(b.TaskDiff)},
		"TaskPRStatus":  {serve: h.WithTask(b.TaskPRStatus)},
		"CreateTaskPR":  {serve: h.WithTask(b.CreateTaskPR)},
		"TaskPRComment": {serve: h.WithTask(b.TaskPRComment)},
		"StreamLogs":    {serve: h.WithTask(b.StreamLogs)},
		"GetTurnUsage":  {serve: h.WithTask(b.GetTurnUsage)},

		"ServeOutput": {serve: h.WithTask(func(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
			b.ServeOutput(w, r, id, r.PathValue("filename"))
		})},

		// Task span / oversight analytics.
		"GetTaskSpans": {serve: h.WithTask(b.GetTaskSpans)},
		"GetOversight": {serve: h.WithTask(b.GetOversight)},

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
