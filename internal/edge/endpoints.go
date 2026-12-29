// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"maps"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/live"
)

// endpoint is what stands behind one route of apicontract.Routes: its handler
// and what a request needs to reach it.
type endpoint struct {
	serve http.HandlerFunc // of a route about no workspace
	// board answers a route about a workspace, whose address starts with
	// apicontract.InWorkspace. Every such route has it and no other route does.
	board func(*handler.Board, http.ResponseWriter, *http.Request)

	// bodyLimit is how many bytes the request may carry, where
	// constants.BodyLimitDefault does not fit.
	bodyLimit int64
	// needsFolder refuses the request while the workspace has no folder: it makes
	// work run in one.
	needsFolder bool
	// superadmin asks for a platform administrator.
	superadmin bool
}

// guarded returns the handler behind its checks. The sign-in is asked for
// first, then the workspace, then its folder.
func (e *Edge) guarded(p endpoint) http.Handler {
	var next http.Handler = p.serve
	if p.board != nil {
		board := p.board
		if p.needsFolder {
			board = handler.WithFolder(board)
		}
		next = e.core.InWorkspace(board)
	}
	next = limitBody(cmp.Or(p.bodyLimit, constants.BodyLimitDefault))(next)
	if p.superadmin {
		next = requireAdministrator(next)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The policy of the console allows the scripts of this server. A file
		// of the workspace is an answer of it too, and is a text or a picture.
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// endpoints returns the endpoint of every route in apicontract.Routes by the
// route's name. all has the routes themselves, once they are mounted.
func (e *Edge) endpoints(all http.Handler, docs *handler.Docs) map[string]endpoint {
	table := coreEndpoints(e.core, all, docs)
	maps.Copy(table, e.ownEndpoints())
	return table
}

// ownEndpoints returns the endpoints of the routes that only a computer of a
// person has.
func (e *Edge) ownEndpoints() map[string]endpoint {
	h := e.core
	return map[string]endpoint{
		// Administration. A server without sign-in has nobody to tell apart.
		"RebuildIndex": {board: (*handler.Board).RebuildIndex, superadmin: e.account.provider != nil},

		// The windows and the terminal of this computer.
		"PickFolder":       {serve: PickFolder},
		"OpenFolder":       {board: OpenFolder},
		"HandleTerminalWS": {board: HandleTerminalWS},

		// The organizations that this computer has joined.
		"ListOrganizations":   {serve: e.ListOrganizations},
		"JoinOrganization":    {serve: e.JoinOrganization},
		"StopJoining":         {serve: e.StopJoining},
		"LeaveOrganization":   {serve: e.LeaveOrganization},
		"SwitchOrganizations": {serve: e.SwitchOrganizations},

		// The boards that a team shares, at the server that this computer has joined.
		"ListTeamBoards":      {serve: e.core.ListTeamBoards},
		"OpenTeamBoard":       {serve: e.core.OpenTeamBoard},
		"ShareWorkspace":      {board: (*handler.Board).ShareWorkspace},
		"ChangeTeamBoard":     {board: (*handler.Board).ChangeTeamBoard},
		"TakeDownTeamBoard":   {board: (*handler.Board).TakeDownTeamBoard},
		"LeaveTeamBoard":      {board: (*handler.Board).LeaveTeamBoard},
		"WriteTeamTask":       {board: (*handler.Board).WriteTeamTask},
		"GetTeamTask":         {board: (*handler.Board).GetTeamTask},
		"EditTeamTask":        {board: (*handler.Board).EditTeamTask},
		"WithdrawTeamTask":    {board: (*handler.Board).WithdrawTeamTask},
		"ChangeTeamTaskOwner": {board: (*handler.Board).ChangeTeamTaskOwner},
		"MoveTeamTask":        {board: (*handler.Board).MoveTeamTask},
		"SayOnTeamTask":       {board: (*handler.Board).SayOnTeamTask},
		"ServeTeamFile":       {board: (*handler.Board).ServeTeamFile},
		"SeeTaskText":         {board: handler.WithTask((*handler.Board).SeeTaskText)},

		// What is coming for the person, and what they are told.
		"GetSchedule":    {serve: e.agenda.GetSchedule},
		"SearchSchedule": {serve: e.agenda.SearchSchedule},
		"StreamSchedule": {serve: e.agenda.StreamSchedule},
		"GetEvent":       {serve: e.agenda.GetEvent},
		"CreateEvent":    {serve: e.agenda.CreateEvent},
		"UpdateEvent":    {serve: e.agenda.UpdateEvent},
		"DeleteEvent":    {serve: e.agenda.DeleteEvent},
		"PlanEvent":      {serve: e.agenda.PlanEvent},
		"OpenEventNote":  {board: e.agenda.OpenEventNote},
		"StreamNotices":  {serve: e.agenda.StreamNotices},
		"SayUsed":        {serve: e.agenda.SayUsed},
		"GetDay":         {serve: e.core.GetDay},

		// The calendars that the person has connected. Their secrets are on this
		// computer.
		"GetCalendars":           {serve: e.calendars.GetCalendars},
		"AddCalendarAddress":     {serve: e.calendars.AddCalendarAddress},
		"ConnectMacCalendars":    {serve: e.calendars.ConnectMacCalendars},
		"ConnectGoogleCalendars": {serve: e.calendars.ConnectGoogleCalendars},
		"CancelCalendars":        {serve: e.calendars.CancelCalendars},
		"SetGoogleApp":           {serve: e.calendars.SetGoogleApp},
		"UpdateCalendarAccount":  {serve: e.calendars.UpdateCalendarAccount},
		"RemoveCalendarAccount":  {serve: e.calendars.RemoveCalendarAccount},
		"AllowCalendarChanges":   {serve: e.calendars.AllowCalendarChanges},
		"ReloadCalendars":        {serve: e.calendars.ReloadCalendars},

		// What writes down what is said. It is a program of this computer, or its key is
		// here.
		"GetSpeech":           {serve: e.speech.GetSpeech},
		"UpdateSpeech":        {serve: e.speech.UpdateSpeech},
		"SetSpeechService":    {serve: e.speech.SetSpeechService},
		"ForgetSpeechService": {serve: e.speech.ForgetSpeechService},
		"Dictate":             {serve: e.speech.Dictate, bodyLimit: constants.BodyLimitDictation},

		// The other devices of the person.
		"ListDevices":     {serve: e.devices.List},
		"ChooseDeviceWay": {serve: e.devices.Choose},
		"OfferDeviceCode": {serve: e.devices.Offer},
		"ConnectDevice":   {serve: e.devices.Connect},
		"RemoveDevice":    {serve: e.devices.Remove},

		// Slack, to which goes what the person has not seen.
		"SlackConnection": {serve: e.slack.SlackConnection},
		"SlackConnect":    {serve: e.slack.SlackConnect},
		"SlackDisconnect": {serve: e.slack.SlackDisconnect},

		// The backups that this server makes.
		"GetBackup":    {serve: e.backups.GetBackup},
		"UpdateBackup": {serve: e.backups.UpdateBackup},
		"MakeBackup":   {serve: e.backups.MakeBackup},

		// Sign-in at latere.ai.
		"Login":        {serve: e.account.Login},
		"Callback":     {serve: e.account.Callback},
		"Logout":       {serve: e.account.Logout},
		"LogoutNotify": {serve: e.account.LogoutNotify},
		"AuthMe":       {serve: e.account.AuthMe},
		"AuthOrgs":     {serve: e.account.AuthOrgs},
		"SwitchOrg":    {serve: e.account.SwitchOrg},

		// Sign-in with a device code (RFC 8628). Where the token has no place to be
		// kept it answers 503, which tells the console to use the redirect sign-in.
		"AuthDeviceStart":  {serve: e.account.AuthDeviceStart},
		"AuthDevicePoll":   {serve: e.account.AuthDevicePoll},
		"AuthDeviceCancel": {serve: e.account.AuthDeviceCancel},

		// Notes, which are files on this computer.
		"ListProjects":      {board: (*handler.Board).ListProjects},
		"CreateProject":     {board: (*handler.Board).CreateProject},
		"ChangeProject":     {board: (*handler.Board).ChangeProject},
		"HandOnProject":     {board: (*handler.Board).HandOnProject},
		"MoveToProject":     {board: (*handler.Board).MoveToProject},
		"ListNotes":         {board: (*handler.Board).ListNotes},
		"CreateNote":        {board: (*handler.Board).CreateNote, bodyLimit: constants.BodyLimitFile},
		"GetNote":           {board: (*handler.Board).GetNote},
		"SaveNote":          {board: (*handler.Board).SaveNote},
		"DeleteNote":        {board: (*handler.Board).DeleteNote},
		"ShareNote":         {board: (*handler.Board).ShareNote},
		"TakeNoteBack":      {board: (*handler.Board).TakeNoteBack},
		"GetNoteTranscript": {board: (*handler.Board).GetNoteTranscript},
		"AddNoteTranscript": {board: (*handler.Board).AddNoteTranscript, bodyLimit: constants.BodyLimitFile},
		"WriteNoteBrief":    {board: (*handler.Board).WriteNoteBrief},
		"RecordNote":        {board: (*handler.Board).RecordNote},
		"AddNoteSound":      {board: (*handler.Board).AddNoteSound, bodyLimit: constants.BodyLimitSound},
		"EndNoteRecording":  {board: (*handler.Board).EndNoteRecording},
		"HearNote":          {board: (*handler.Board).HearNote},
		"PlayNoteSound":     {board: (*handler.Board).PlayNoteSound},
		"DeleteNoteSound":   {board: (*handler.Board).DeleteNoteSound},
		"WriteUpNote":       {board: (*handler.Board).WriteUpNote},
		"DraftAgent":        {board: (*handler.Board).DraftAgent},
		"AcceptProposal":    {board: (*handler.Board).AcceptProposal, needsFolder: true},
		"DismissProposal":   {board: (*handler.Board).DismissProposal},

		// Shipping, and GitHub with the connection that the person made. Their
		// credentials are on this computer.
		"GetShipping":          {board: (*handler.Board).GetShipping},
		"GetShippingProposals": {board: (*handler.Board).GetShippingProposals},
		"GetShippingChanges":   {board: (*handler.Board).GetShippingChanges},
		"GetRecord":            {board: (*handler.Board).GetRecord},
		"GetCommit":            {board: (*handler.Board).GetCommit},
		"GetRuleHolders":       {board: (*handler.Board).GetRuleHolders},
		"FindHooks":            {board: (*handler.Board).FindHooks, needsFolder: true},
		"ListHookFiles":        {board: (*handler.Board).ListHookFiles},
		"AnswerHookFile":       {board: (*handler.Board).AnswerHookFile},
		// The app of a task, which runs on this computer.
		"FindPrograms":  {board: (*handler.Board).FindPrograms, needsFolder: true},
		"StartPreview":  {board: (*handler.Board).StartPreview, needsFolder: true},
		"StopPreview":   {board: (*handler.Board).StopPreview},
		"PreviewOutput": {board: (*handler.Board).PreviewOutput},

		// What the users of the app have. The keys of its sources are on this computer.
		"ListIssues":         {board: (*handler.Board).ListIssues},
		"GetIssueText":       {board: (*handler.Board).GetIssueText},
		"GetProduction":      {board: (*handler.Board).GetProduction},
		"ConnectProduction":  {board: (*handler.Board).ConnectProduction, needsFolder: true},
		"ForgetProduction":   {board: (*handler.Board).ForgetProduction},
		"GetProductionError": {board: (*handler.Board).GetProductionError},
		"PutErrorAside":      {board: (*handler.Board).PutErrorAside},

		"MakeRelease":         {board: (*handler.Board).MakeRelease},
		"ReleaseRuns":         {board: (*handler.Board).ReleaseRuns},
		"ShippingChecks":      {board: (*handler.Board).ShippingChecks},
		"ShippingCheckLog":    {board: (*handler.Board).ShippingCheckLog},
		"ShippingReviews":     {board: (*handler.Board).ShippingReviews},
		"PullToReview":        {board: (*handler.Board).PullToReview},
		"PullReading":         {board: (*handler.Board).PullReading},
		"ReadPull":            {board: (*handler.Board).ReadPull},
		"PostReview":          {board: (*handler.Board).PostReview},
		"AnswerReview":        {board: (*handler.Board).AnswerReview},
		"RunCheckAgain":       {board: (*handler.Board).RunCheckAgain},
		"MergePull":           {board: (*handler.Board).MergePull},
		"TellOfPull":          {board: (*handler.Board).TellOfPull},
		"ContinuePull":        {board: (*handler.Board).ContinuePull, needsFolder: true},
		"RepairBranch":        {board: (*handler.Board).RepairBranch},
		"TaskShipping":        {board: handler.WithTask((*handler.Board).TaskShipping)},
		"TaskPRStatus":        {board: handler.WithTask((*handler.Board).TaskPRStatus)},
		"GitHubConnection":    {serve: h.GitHubConnection},
		"GitHubConnect":       {serve: h.GitHubConnect},
		"GitHubDisconnect":    {serve: h.GitHubDisconnect},
		"SetGitHubApp":        {serve: h.SetGitHubApp},
		"GitHubCreatePull":    {serve: h.GitHubCreatePull},
		"GitHubCreateComment": {serve: h.GitHubCreateComment},

		// Linear, with the key of the person, which is on this computer as well.
		"LinearConnection": {serve: h.LinearConnection},
		"LinearConnect":    {serve: h.LinearConnect},
		"LinearDisconnect": {serve: h.LinearDisconnect},
		"ListLinearTeams":  {serve: h.ListLinearTeams},
	}
}

// coreEndpoints returns the endpoints that the core answers by itself.
func coreEndpoints(h *handler.Handler, all http.Handler, docs *handler.Docs) map[string]endpoint {
	return map[string]endpoint{
		// Debug & monitoring.
		"Health":            {serve: h.Health},
		"GetSpanStats":      {board: (*handler.Board).GetSpanStats},
		"GetRuntimeStatus":  {serve: h.GetRuntimeStatus},
		"GetStorage":        {serve: h.GetStorage},
		"FreeStorage":       {serve: h.FreeStorage},
		"BoardManifest":     {board: (*handler.Board).BoardManifest},
		"TaskBoardManifest": {board: handler.WithTask((*handler.Board).TaskBoardManifest)},

		// File listing.
		"GetFiles": {board: (*handler.Board).GetFiles},

		// Server configuration.
		"GetConfig":             {serve: h.GetConfig},
		"OpenFolderAsWorkspace": {serve: h.OpenFolderAsWorkspace},

		// Workspace management.
		"ListWorkspaces":   {serve: h.ListWorkspaces},
		"CreateWorkspace":  {serve: h.CreateWorkspace},
		"UpdateWorkspace":  {serve: h.UpdateWorkspace},
		"MoveSpecs":        {serve: h.MoveSpecs},
		"DeleteWorkspace":  {serve: h.DeleteWorkspace},
		"OpenWorkspace":    {serve: h.OpenWorkspace},
		"GetWorkspace":     {board: (*handler.Board).GetWorkspace},
		"UpdateAutomation": {board: (*handler.Board).UpdateAutomation},

		// Spec tree.
		"GetSpecTree":               {board: (*handler.Board).GetSpecTree},
		"SpecTreeStream":            {board: (*handler.Board).SpecTreeStream},
		"GetGraph":                  {board: (*handler.Board).GetGraph},
		"SpecTransition":            {board: (*handler.Board).SpecTransition},
		"StaleCandidates":           {board: (*handler.Board).StaleCandidates},
		"DismissAllStaleCandidates": {board: (*handler.Board).DismissAllStaleCandidates},

		// Comments on files.
		"ListComments":   {board: (*handler.Board).ListComments},
		"BeginComment":   {board: (*handler.Board).BeginComment},
		"AnswerComment":  {board: (*handler.Board).AnswerComment},
		"ChangeComment":  {board: (*handler.Board).ChangeComment},
		"SendComments":   {board: (*handler.Board).SendComments},
		"StreamComments": {board: (*handler.Board).StreamComments},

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
		"ListRoutines":          {board: (*handler.Board).ListRoutines},
		"ListRoutineRuns":       {board: (*handler.Board).ListRoutineRuns},
		"CreateRoutine":         {board: (*handler.Board).CreateRoutine, needsFolder: true},
		"UpdateRoutine":         {board: (*handler.Board).UpdateRoutine},
		"UpdateRoutineSchedule": {board: (*handler.Board).UpdateRoutineSchedule},
		"TriggerRoutine":        {board: (*handler.Board).TriggerRoutine, needsFolder: true},

		// Pages. Their files are not in the contract, see mountPages.
		"ListPages":  {board: (*handler.Board).ListPages},
		"DeletePage": {board: (*handler.Board).DeletePage},

		// The docs, which are embedded.
		"ListDocs":      {serve: docs.ListDocs},
		"GetDoc":        {serve: docs.GetDoc},
		"SearchDocs":    {serve: docs.SearchDocs},
		"ServeDocAsset": {serve: docs.ServeDocAsset},

		// Every stream of a page in one connection.
		"OpenLive": {serve: live.Over(all, fromOwnPage)},

		// The agent session and its messages.
		"GetAgentSessionStatus": {board: (*handler.Board).GetAgentSessionStatus},
		"StartAgentSession":     {board: (*handler.Board).StartAgentSession},
		"StopAgentSession":      {board: (*handler.Board).StopAgentSession},
		"GetAgentMessages":      {board: (*handler.Board).GetAgentMessages},
		"SendAgentMessage":      {board: (*handler.Board).SendAgentMessage},
		"ClearAgentMessages":    {board: (*handler.Board).ClearAgentMessages},
		"StreamAgentMessages":   {board: (*handler.Board).StreamAgentMessages},
		"InterruptAgentMessage": {board: (*handler.Board).InterruptAgentMessage},
		"UndoPlanningRound":     {board: (*handler.Board).UndoPlanningRound},
		"GetAgentCommands":      {board: (*handler.Board).GetAgentCommands},
		"GetChatStarts":         {board: (*handler.Board).GetChatStarts},
		"UpdateTaskPromptTool":  {board: (*handler.Board).UpdateTaskPromptTool},

		// The list of agent sessions.
		"ListAgentSessions":   {board: (*handler.Board).ListAgentSessions},
		"CreateAgentSession":  {board: (*handler.Board).CreateAgentSession},
		"PatchAgentSession":   {board: (*handler.Board).PatchAgentSession},
		"TakeChatMessageBack": {board: (*handler.Board).TakeChatMessageBack},
		"DeleteAgentSession":  {board: (*handler.Board).DeleteAgentSession},

		// Environment configuration.
		"GetEnvConfig":    {serve: h.GetEnvConfig},
		"UpdateEnvConfig": {serve: h.UpdateEnvConfig},
		"TestAccount":     {serve: h.TestAccount},

		// System prompt templates.
		"ListSystemPrompts":  {serve: h.ListSystemPrompts},
		"GetSystemPrompt":    {serve: h.GetSystemPrompt},
		"UpdateSystemPrompt": {serve: h.UpdateSystemPrompt},
		"DeleteSystemPrompt": {serve: h.DeleteSystemPrompt},

		// Whiteboard.
		"ListDrawings":  {board: (*handler.Board).ListDrawings},
		"CreateDrawing": {board: (*handler.Board).CreateDrawing},
		"GetDrawing":    {board: (*handler.Board).GetDrawing},
		"SaveDrawing":   {board: (*handler.Board).SaveDrawing, bodyLimit: constants.BodyLimitWhiteboard},
		"RenameDrawing": {board: (*handler.Board).RenameDrawing},
		"DeleteDrawing": {board: (*handler.Board).DeleteDrawing},

		// Files that a person gives to an agent.
		"KeepFile":         {board: (*handler.Board).KeepFile, bodyLimit: attachment.MostBytes},
		"ServeWaitingFile": {board: (*handler.Board).ServeWaitingFile},
		"ServeTaskFile":    {board: handler.WithTask((*handler.Board).ServeTaskFile)},
		"ServeChatFile":    {board: (*handler.Board).ServeChatFile},

		// File explorer.
		"ExplorerTree":        {board: (*handler.Board).ExplorerTree},
		"ExplorerStream":      {board: (*handler.Board).ExplorerStream},
		"ExplorerReadFile":    {board: (*handler.Board).ExplorerReadFile},
		"ExplorerWriteFile":   {board: (*handler.Board).ExplorerWriteFile, bodyLimit: constants.BodyLimitFile},
		"ExplorerCreate":      {board: (*handler.Board).ExplorerCreate},
		"ExplorerRename":      {board: (*handler.Board).ExplorerRename},
		"ExplorerDelete":      {board: (*handler.Board).ExplorerDelete},
		"ExplorerFileStream":  {board: (*handler.Board).ExplorerFileStream},
		"ExplorerTaskPrompts": {board: (*handler.Board).ExplorerTaskPrompts},

		// Git workspace operations.
		"GitStatus":          {board: (*handler.Board).GitStatus},
		"GitStatusStream":    {board: (*handler.Board).GitStatusStream},
		"GitPush":            {board: (*handler.Board).GitPush},
		"GitSyncWorkspace":   {board: (*handler.Board).GitSyncWorkspace},
		"GetLineQuestions":   {board: (*handler.Board).GetLineQuestions},
		"SettleLineQuestion": {board: (*handler.Board).SettleLineQuestion},
		"GitRebaseOnMain":    {board: (*handler.Board).GitRebaseOnMain},
		"GitBranches":        {board: (*handler.Board).GitBranches},
		"GitCheckout":        {board: (*handler.Board).GitCheckout},
		"GitCreateBranch":    {board: (*handler.Board).GitCreateBranch},

		// Usage & statistics.
		"GetUsageStats": {board: (*handler.Board).GetUsageStats},
		"GetStats":      {board: (*handler.Board).GetStats},

		// All tasks.
		"ListTasks":                {board: (*handler.Board).ListTasks},
		"StreamTasks":              {board: (*handler.Board).StreamTasks},
		"CreateTask":               {board: (*handler.Board).CreateTask, needsFolder: true},
		"BatchCreateTasks":         {board: (*handler.Board).BatchCreateTasks, needsFolder: true},
		"GenerateMissingTitles":    {board: (*handler.Board).GenerateMissingTitles},
		"GenerateMissingOversight": {board: (*handler.Board).GenerateMissingOversight},
		"SearchTasks":              {board: (*handler.Board).SearchTasks},
		"ArchiveAllDone":           {board: (*handler.Board).ArchiveAllDone},
		"UnarchiveTasks":           {board: (*handler.Board).UnarchiveTasks},
		"ListSummaries":            {board: (*handler.Board).ListSummaries},
		"ListDeletedTasks":         {board: (*handler.Board).ListDeletedTasks},
		"ListArchivedTasks":        {board: (*handler.Board).ListArchivedTasks},
		"ListTasksBehind":          {board: (*handler.Board).ListTasksBehind},
		"ListTaskSizes":            {board: (*handler.Board).ListTaskSizes},
		"ListTasksToLookAt":        {board: (*handler.Board).ListTasksToLookAt},

		// One task.
		"GetTask":           {board: handler.WithTask((*handler.Board).GetTask)},
		"MoveTask":          {board: handler.WithTask((*handler.Board).MoveTask)},
		"UpdateTask":        {board: handler.WithTask((*handler.Board).UpdateTask)},
		"DeleteTask":        {board: handler.WithTask((*handler.Board).DeleteTask)},
		"GetEvents":         {board: handler.WithTask((*handler.Board).GetEvents)},
		"SubmitFeedback":    {board: handler.WithTask((*handler.Board).SubmitFeedback), bodyLimit: constants.BodyLimitFeedback, needsFolder: true},
		"TakeMessageBack":   {board: handler.WithTask((*handler.Board).TakeMessageBack)},
		"GetEvidence":       {board: handler.WithTask((*handler.Board).GetEvidence)},
		"ServeEvidence":     {board: handler.WithTask((*handler.Board).ServeEvidence)},
		"ListTaskComments":  {board: handler.WithTask((*handler.Board).ListTaskComments)},
		"BeginTaskComment":  {board: handler.WithTask((*handler.Board).BeginTaskComment)},
		"AnswerTaskComment": {board: handler.WithTask((*handler.Board).AnswerTaskComment)},
		"ChangeTaskComment": {board: handler.WithTask((*handler.Board).ChangeTaskComment)},
		"AnswerRemarks":     {board: handler.WithTask((*handler.Board).AnswerRemarks)},
		"ReadRemarks":       {board: handler.WithTask((*handler.Board).ReadRemarks)},
		"StopTurn":          {board: handler.WithTask((*handler.Board).StopTurn)},
		"CompleteTask":      {board: handler.WithTask((*handler.Board).CompleteTask)},
		"TakeOutTask":       {board: handler.WithTask((*handler.Board).TakeOutTask)},
		"TakeBackTask":      {board: handler.WithTask((*handler.Board).TakeBackTask), needsFolder: true},
		"ResumeTask":        {board: handler.WithTask((*handler.Board).ResumeTask), needsFolder: true},
		"SyncTask":          {board: handler.WithTask((*handler.Board).SyncTask), needsFolder: true},
		"TestTask":          {board: handler.WithTask((*handler.Board).TestTask), needsFolder: true},
		"RunHookAgain":      {board: handler.WithTask((*handler.Board).RunHookAgain), needsFolder: true},
		"ReviewTask":        {board: handler.WithTask((*handler.Board).ReviewTask), needsFolder: true},
		"ReviewTranscript":  {board: handler.WithTask((*handler.Board).ReviewTranscript)},

		"TaskCommits":  {board: handler.WithTask((*handler.Board).TaskCommits)},
		"TaskDiff":     {board: handler.WithTask((*handler.Board).TaskDiff)},
		"StreamLogs":   {board: handler.WithTask((*handler.Board).StreamLogs)},
		"GetTurnUsage": {board: handler.WithTask((*handler.Board).GetTurnUsage)},

		"ServeOutput": {board: handler.WithTask(func(b *handler.Board, w http.ResponseWriter, r *http.Request, id uuid.UUID) {
			b.ServeOutput(w, r, id, r.PathValue("filename"))
		})},

		"ServeHookOutput": {board: handler.WithTask((*handler.Board).ServeHookOutput)},

		// Task span / oversight analytics.
		"GetTaskSpans": {board: handler.WithTask((*handler.Board).GetTaskSpans)},
		"GetOversight": {board: handler.WithTask((*handler.Board).GetOversight)},

		// Sign-in to the agents' own accounts.
		"StartSignIn":  {serve: h.StartSignIn},
		"SignInStatus": {serve: h.SignInStatus},
		"CancelSignIn": {serve: h.CancelSignIn},
	}
}
