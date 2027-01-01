// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package apicontract

import (
	"net/http"
	"slices"
)

// Route describes a single HTTP API endpoint.
type Route struct {
	// On is the program that answers it.
	On Place
	// Method is the HTTP verb: GET, POST, PUT, PATCH, or DELETE.
	Method string
	// Pattern is the URL pattern accepted by http.ServeMux (may contain {id}).
	Pattern string
	// Name is unique, and the program has the endpoint in its table under it. A
	// handler in internal/handler is the method of this name (e.g. "ListTasks").
	Name string
	// Description is a short human-readable summary of what the route does.
	Description string
	// Tags are logical group labels used for documentation and filtering.
	Tags []string
	// KeyInURL marks an address that a browser opens without being able to set
	// a header: an event stream, a WebSocket, an image or a download.
	// The key of the computer is accepted there as ?token= too.
	KeyInURL bool
	// Open marks an address of the computer that needs no key, because it is how
	// one is got.
	Open bool
}

// Place is a program that answers routes.
type Place string

const (
	// Computer is `wallfacer run`, which has the code, the tasks and the agents of a person.
	Computer Place = "computer"
	// Server is `wallfacer web`, where a team meets.
	Server Place = "server"
)

// FullPattern returns the combined "METHOD /pattern" string expected by
// http.ServeMux.HandleFunc (Go 1.22+ syntax).
func (r Route) FullPattern() string {
	return r.Method + " " + r.Pattern
}

// InWorkspace is how the address of every route about a workspace starts, and only
// of those: such a route is answered by the board of the workspace, to those who
// may see it. Comments elsewhere write … in its place, as in …/tasks.
const InWorkspace = "/api/o/{org}/w/{workspace}"

// Routes is the single source of truth for all HTTP API endpoints: those of the
// computer, which are below, and then those of the server, in routes_server.go. The
// order determines the order in generated artifacts.
//
// No address is on both, so it tells a client whom to ask. The one exception is that
// of OpenLive, which carries the streams of whichever program is asked.
var Routes = slices.Concat(answeredOn(Computer, onComputer), answeredOn(Server, onServer))

// On returns the routes that a program answers.
func On(p Place) []Route {
	var routes []Route
	for _, r := range Routes {
		if r.On == p {
			routes = append(routes, r)
		}
	}
	return routes
}

func answeredOn(p Place, routes []Route) []Route {
	for i := range routes {
		routes[i].On = p
	}
	return routes
}

var onComputer = []Route{

	// --- Debug & monitoring ---

	{
		Method: http.MethodGet, Pattern: "/api/debug/health", Name: "Health",
		Description: "Operational health check: goroutine count, task counts, uptime.",
		Tags:        []string{"debug"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/debug/spans", Name: "GetSpanStats",
		Description: "Aggregate span timing statistics across all tasks.",
		Tags:        []string{"debug"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/debug/runtime", Name: "GetRuntimeStatus",
		Description: "Live server internals: pending goroutines, memory, task states, containers.",
		Tags:        []string{"debug"},
	},

	// --- File listing ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/files", Name: "GetFiles",
		Description: "File listing for @ mention autocomplete.",
		Tags:        []string{"files"},
	},

	// --- Server configuration ---

	{
		Method: http.MethodGet, Pattern: "/api/config", Name: "GetConfig",
		Description: "Get the settings of the server: its version, the agents that can be used, sign-in and GitHub.",
		Tags:        []string{"config"},
	},

	// --- Workspace selection ---

	{
		Method: http.MethodPost, Pattern: "/api/workspaces/pick-folder", Name: "PickFolder",
		Description: "Open the folder window of the operating system on the server's machine and return the chosen absolute path. 501 where it cannot be opened; folder_window of GET /api/workspaces says so beforehand.",
		Tags:        []string{"workspaces"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/workspaces/open", Name: "OpenFolderAsWorkspace",
		Description: "Open the workspace that has exactly the folder at a path (\"~\" is the home folder), and create one when there is none.",
		Tags:        []string{"workspaces"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/workspaces", Name: "ListWorkspaces",
		Description: "List workspaces visible to the caller, the one opened last first.",
		Tags:        []string{"workspaces"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/workspaces", Name: "CreateWorkspace",
		Description: "Create a workspace (stable id, random storage key) from a name and folder set.",
		Tags:        []string{"workspaces"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/workspaces/{id}", Name: "UpdateWorkspace",
		Description: "Rename a workspace and/or replace its folder set without re-keying its history.",
		Tags:        []string{"workspaces"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/workspaces/{id}", Name: "DeleteWorkspace",
		Description: "Delete a workspace with its tasks and chats. The requests about it that are still open end.",
		Tags:        []string{"workspaces"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/workspaces/{id}/open", Name: "OpenWorkspace",
		Description: "Open a workspace, remember it as the one opened last, and return what GetWorkspace does. Nobody else's window changes.",
		Tags:        []string{"workspaces"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/workspaces/{id}/move-specs", Name: "MoveSpecs",
		Description: "Write the specs that the app has of a repository into a folder of it, and commit them there. All of them, or none.",
		Tags:        []string{"workspaces", "specs"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace, Name: "GetWorkspace",
		Description: "Get a workspace: its folders, its limit of parallel tasks, its automation switches and the state of its watchers.",
		Tags:        []string{"workspaces"},
	},
	{
		Method: http.MethodPut, Pattern: InWorkspace + "/automation", Name: "UpdateAutomation",
		Description: "Set the automation switches of a workspace that the body has (autoimplement, repair, autosubmit, release).",
		Tags:        []string{"workspaces"},
	},

	// --- The boards that a team shares ---

	{
		Method: http.MethodGet, Pattern: "/api/team/boards", Name: "ListTeamBoards",
		Description: "List the boards of the team that the person sees, with the workspace here that shows each, or the repositories that are missing for it.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/team/boards/{board}/open", Name: "OpenTeamBoard",
		Description: "Return the workspace that shows a board of the team, and make one when there is none. The folders of repositories that no workspace has are given in folders.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/team", Name: "ShareWorkspace",
		Description: "Share the workspace as a board of the team, under a name. All tasks that are not over are on it.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPatch, Pattern: InWorkspace + "/team", Name: "ChangeTeamBoard",
		Description: "Give the board that the workspace shows another name or another owner.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/team", Name: "TakeDownTeamBoard",
		Description: "End that the team shares the board. The tasks of this computer stay in the workspace.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/team/leave", Name: "LeaveTeamBoard",
		Description: "Have the workspace show the tasks of the person alone again. Those that they have on the board go back to the team.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/team/tasks", Name: "WriteTeamTask",
		Description: "Write a task on the board of the team for whoever takes it, or ask somebody to take it.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/team/tasks/{task}", Name: "GetTeamTask",
		Description: "Get all of a task on the board of the team: its text, what was said and what has happened.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPatch, Pattern: InWorkspace + "/team/tasks/{task}", Name: "EditTeamTask",
		Description: "Change the text of a task on the board of the team, by the version that was changed.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/team/tasks/{task}", Name: "WithdrawTeamTask",
		Description: "Take a task from the board of the team that nobody works on.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/team/tasks/{task}/owner", Name: "ChangeTeamTaskOwner",
		Description: "Take a task, ask somebody to take it, decline, or give it back. One that is given back goes with the work that was done here, which is pushed to the remote first.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/team/tasks/{task}/move", Name: "MoveTeamTask",
		Description: "Put a task behind another one in the backlog of the team, or first.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/team/tasks/{task}/messages", Name: "SayOnTeamTask",
		Description: "Write to the others about a task on the board of the team.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/team/files/{file}", Name: "ServeTeamFile",
		Description: "Get a file that the text of a task on the board of the team names.",
		Tags:        []string{"team"},
	},

	// --- Routines ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/routines/runs", Name: "ListRoutineRuns",
		Description: "List the runs of all routines between two times: the first of each day, for one that runs several times a day.",
		Tags:        []string{"routines"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/routines", Name: "CreateRoutine",
		Description: "Create a new routine card that spawns instance tasks on a fixed interval.",
		Tags:        []string{"routines"},
	},
	{
		Method: http.MethodPatch, Pattern: InWorkspace + "/routines/{id}", Name: "UpdateRoutine",
		Description: "Change the prompt of a routine or what its tasks are given; unset fields are left unchanged.",
		Tags:        []string{"routines"},
	},
	{
		Method: http.MethodPatch, Pattern: InWorkspace + "/routines/{id}/schedule", Name: "UpdateRoutineSchedule",
		Description: "Update a routine's interval or enabled flag; unset fields are left unchanged.",
		Tags:        []string{"routines"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/routines/{id}/trigger", Name: "TriggerRoutine",
		Description: "Fire a routine immediately, bypassing the schedule; the scheduled cycle continues.",
		Tags:        []string{"routines"},
	},

	// --- Agents ---

	{
		Method: http.MethodGet, Pattern: "/api/agents", Name: "ListAgents",
		Description: "List all registered sub-agent roles (built-in catalog).",
		Tags:        []string{"agents"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/agents/{slug}", Name: "GetAgent",
		Description: "Get one agent's full descriptor including its prompt template body.",
		Tags:        []string{"agents"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/agents", Name: "CreateAgent",
		Description: "Create a user-authored agent (rejects slugs that shadow a built-in).",
		Tags:        []string{"agents"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/agents/draft", Name: "DraftAgent",
		Description: "Have an agent describe a new one from what it is to be good at. Nothing is stored.",
		Tags:        []string{"agents"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/agents/{slug}", Name: "UpdateAgent",
		Description: "Update a user-authored agent; 409 for built-in slugs.",
		Tags:        []string{"agents"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/agents/{slug}", Name: "DeleteAgent",
		Description: "Delete a user-authored agent; 409 for built-in slugs.",
		Tags:        []string{"agents"},
	},

	// --- Flows ---

	{
		Method: http.MethodGet, Pattern: "/api/flows", Name: "ListFlows",
		Description: "List all registered flows (built-in catalog).",
		Tags:        []string{"flows"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/flows/{slug}", Name: "GetFlow",
		Description: "Get one flow's full descriptor including its step chain and agent names.",
		Tags:        []string{"flows"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/flows", Name: "CreateFlow",
		Description: "Create a user-authored flow (rejects slugs that shadow a built-in).",
		Tags:        []string{"flows"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/flows/{slug}", Name: "UpdateFlow",
		Description: "Update a user-authored flow; 409 for built-in slugs.",
		Tags:        []string{"flows"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/flows/{slug}", Name: "DeleteFlow",
		Description: "Delete a user-authored flow; 409 for built-in slugs.",
		Tags:        []string{"flows"},
	},

	{
		Method: http.MethodGet, Pattern: "/api/definitions/problems", Name: "ListDefinitionProblems",
		Description: "List the user's agent and flow files that could not be used, each with the reason.",
		Tags:        []string{"agents", "flows"},
	},

	// --- Spec tree ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/specs/tree", Name: "GetSpecTree",
		Description: "Get the full spec tree with metadata and progress.",
		Tags:        []string{"specs"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/specs/stream", Name: "SpecTreeStream",
		Description: "SSE stream of spec tree change notifications.",
		Tags:        []string{"specs"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/graph", Name: "GetGraph",
		Description: "Get the unified spec+task dependency graph (nodes, typed edges, blocked set) for the Map.",
		Tags:        []string{"specs", "tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/specs/stale-candidates", Name: "StaleCandidates",
		Description: "Advisory scan: complete specs whose affects files changed since the spec's updated date. No mutation; returns {candidates:[{path,files,reason}]}.",
		Tags:        []string{"specs"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/specs/changes", Name: "SpecChanges",
		Description: "What has changed in the files that a spec affects since the spec was last updated, as one patch. Query: path, and workspace for the folder that it is relative to.",
		Tags:        []string{"specs"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/specs/dismiss-stale-candidates", Name: "DismissAllStaleCandidates",
		Description: "Bulk-dismiss every stale candidate by bumping its updated timestamp (status unchanged), one commit per workspace. Returns {dismissed:N}.",
		Tags:        []string{"specs"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/specs/transition", Name: "SpecTransition",
		Description: "Spec lifecycle transition. Body {action, ...}: dispatch and undispatch take paths[] (dispatch also run) and return the specs with their tasks and those left out with a code and a message; validate, stale, unstale, dismiss-stale, force-complete, archive, unarchive and migrate take one path and return {path, status}. workspace names the folder that the paths are relative to.",
		Tags:        []string{"specs"},
	},

	// --- Comments on files ---
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/comments", Name: "ListComments",
		Description: "The comments on files of the workspace, with where their lines are now and who has or gets them.",
		Tags:        []string{"comments"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/comments", Name: "BeginComment",
		Description: "Comment on lines of a file.",
		Tags:        []string{"comments"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/comments/send", Name: "SendComments",
		Description: "Give comments to the agents that they are for: the chat about a spec, and the task that wrote the lines of another file. Without one, or with new, to a new one.",
		Tags:        []string{"comments"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/comments/stream", Name: "StreamComments",
		Description: "Says when the comments on files of the workspace have changed.",
		Tags:        []string{"comments"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/comments/{thread}", Name: "AnswerComment",
		Description: "Write below a comment on a file.",
		Tags:        []string{"comments"},
	},
	{
		Method: http.MethodPatch, Pattern: InWorkspace + "/comments/{thread}", Name: "ChangeComment",
		Description: "Resolve a comment on a file or open it again, or change the text of one that no agent has yet.",
		Tags:        []string{"comments"},
	},

	// --- The organizations of this computer ---
	{
		Method: http.MethodGet, Pattern: "/api/organizations", Name: "ListOrganizations",
		Description: "The organizations that this computer has joined, how each is connected, and how far it is in joining another one.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/organizations", Name: "JoinOrganization",
		Description: "Ask a server for a code, with its address and a name for this computer. It joins once a person has confirmed the code on the page of the answer.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/organizations", Name: "SwitchOrganizations",
		Description: "Say whether this computer may connect to the servers of its organizations, and to one for comments.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/organizations/joining", Name: "StopJoining",
		Description: "Give up joining an organization, or forget why it has failed.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/organizations/{organization}", Name: "LeaveOrganization",
		Description: "Have this computer leave an organization. Its workspaces stay here.",
		Tags:        []string{"team"},
	},

	// --- Pages ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/files/touched", Name: "ListTouchedFiles",
		Description: "The files of the workspace whose newest change is the work of a task that the person can open, the newest first and at most 200. A file that was changed after the task is not among them.",
		Tags:        []string{"files"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/pages", Name: "ListPages",
		Description: "The web pages and pictures that Wallfacer keeps for the workspace, the one that changed last first.",
		Tags:        []string{"files"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/pages", Name: "DeletePage",
		Description: "Delete a page that Wallfacer keeps for good; ?path= names it as the list does. One that begins its folder goes with all that is in there.",
		Tags:        []string{"files"},
	},

	// --- Documentation ---

	{
		Method: http.MethodGet, Pattern: "/api/docs", Name: "ListDocs",
		Description: "List the pages of the embedded docs in reading order. ?lang= asks for another language than English, such as zh; what it lacks is in English.",
		Tags:        []string{"docs"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/docs/{slug...}", Name: "GetDoc",
		Description: "Serve one page of the docs as Markdown, in the language of ?lang= if there is one in it.",
		Tags:        []string{"docs"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/docs-search", Name: "SearchDocs",
		Description: "Search the titles and the text of the docs for ?q=, in the language of ?lang=; at most 20 hits, those in a title first.",
		Tags:        []string{"docs"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/docs-asset/{path...}", Name: "ServeDocAsset",
		Description: "Serve a picture of the embedded docs; other files are refused.",
		Tags:        []string{"docs"},
		KeyInURL:    true,
	},

	// --- Streams ---

	{
		Method: http.MethodGet, Pattern: "/api/live", Name: "OpenLive",
		Description: "WebSocket that carries every stream a page follows: it asks for one by its address and gets the answer in pieces; 403 when the origin is another host. The server has the same address for its own streams.",
		Tags:        []string{"streams"},
		KeyInURL:    true,
	},

	// --- Terminal ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/terminal/ws", Name: "HandleTerminalWS",
		Description: "WebSocket of the interactive host terminal; 403 when the terminal is disabled or the origin is another host.",
		Tags:        []string{"terminal"},
		KeyInURL:    true,
	},

	// --- Agent messages ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/agent/messages", Name: "GetAgentMessages",
		Description: "Retrieve conversation history.",
		Tags:        []string{"agent"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/agent/messages", Name: "SendAgentMessage",
		Description: "Send a message to the agent of a chat. It is answered at once or, while the agent answers another, after that.",
		Tags:        []string{"agent"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/agent/messages", Name: "ClearAgentMessages",
		Description: "Clear conversation history.",
		Tags:        []string{"agent"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/agent/messages/stream", Name: "StreamAgentMessages",
		Description: "Stream the agent's response tokens.",
		Tags:        []string{"agent"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/agent/messages/interrupt", Name: "InterruptAgentMessage",
		Description: "Interrupt the current agent turn.",
		Tags:        []string{"agent"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/agent/undo", Name: "UndoPlanningRound",
		Description: "Undo the last agent-session round (git reset --hard on the last commit carrying the Plan-Round trailer).",
		Tags:        []string{"agent"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/agent/commands", Name: "GetAgentCommands",
		Description: "List the slash commands, or those that fit the spec that ?spec= names.",
		Tags:        []string{"agent"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/agent/starts", Name: "GetChatStarts",
		Description: "List the ways to begin a chat that fit the folders of the workspace, or the spec that ?spec= names.",
		Tags:        []string{"agent"},
	},

	// --- Agent sessions ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/agent/sessions", Name: "ListAgentSessions",
		Description: "List agent sessions of the workspace.",
		Tags:        []string{"agent"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/agent/sessions", Name: "CreateAgentSession",
		Description: "Create a new agent session.",
		Tags:        []string{"agent"},
	},
	{
		Method: http.MethodPatch, Pattern: InWorkspace + "/agent/sessions/{id}", Name: "PatchAgentSession",
		Description: "Mutate an agent session: {name} renames; {state: archived|visible|active} archives, restores, or activates it.",
		Tags:        []string{"agent"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/agent/sessions/{id}", Name: "DeleteAgentSession",
		Description: "Permanently delete an archived agent session and its stored conversation.",
		Tags:        []string{"agent"},
	},

	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/agent/sessions/{id}/messages/{message}", Name: "TakeChatMessageBack",
		Description: "Take back a message that waits for its turn in an agent session.",
		Tags:        []string{"agent"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/agent/sessions/{id}/changes/{change}", Name: "DoChatChange",
		Description: "Do what the agent of a session has asked for on the board, once. {start: true} starts a task that is made, when what it waits for has landed.",
		Tags:        []string{"agent"},
	},

	// --- Environment configuration ---

	{
		Method: http.MethodGet, Pattern: "/api/env", Name: "GetEnvConfig",
		Description: "Get environment configuration (tokens masked).",
		Tags:        []string{"env"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/env", Name: "UpdateEnvConfig",
		Description: "Update environment file; omitted/empty token fields are preserved.",
		Tags:        []string{"env"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/env/test", Name: "TestAccount",
		Description: "Ask an agent of an account a short question, with the credentials sent or saved.",
		Tags:        []string{"env"},
	},
	// --- System prompt templates (user-overridable built-in prompts) ---

	{
		Method: http.MethodGet, Pattern: "/api/system-prompts", Name: "ListSystemPrompts",
		Description: "List all built-in system prompt templates with override status and content.",
		Tags:        []string{"system-prompts"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/system-prompts/{name}", Name: "GetSystemPrompt",
		Description: "Get a single built-in system prompt template by name.",
		Tags:        []string{"system-prompts"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/system-prompts/{name}", Name: "UpdateSystemPrompt",
		Description: "Write a user override for a built-in system prompt template; validates the template before writing.",
		Tags:        []string{"system-prompts"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/system-prompts/{name}", Name: "DeleteSystemPrompt",
		Description: "Remove the user override for a built-in system prompt template, restoring the embedded default.",
		Tags:        []string{"system-prompts"},
	},

	// --- Files for an agent ---

	{
		Method: http.MethodPost, Pattern: InWorkspace + "/attachments", Name: "KeepFile",
		Description: "Keep the body as the file ?name=, until a request that creates a task or sends a message names its ID in files. After seven days it is removed.",
		Tags:        []string{"files"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/attachments/{file}", Name: "ServeWaitingFile",
		Description: "A file that waits to be sent. A picture and text are shown by a browser, everything else is a download, and nothing in it runs.",
		Tags:        []string{"files"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/files/{name}", Name: "ServeTaskFile",
		Description: "A file that came with a task or with a message to it.",
		Tags:        []string{"files"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/agent/sessions/{id}/files/{name}", Name: "ServeChatFile",
		Description: "A file that came with a message in an agent session.",
		Tags:        []string{"files"},
		KeyInURL:    true,
	},

	// --- Whiteboard ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/whiteboards", Name: "ListDrawings",
		Description: "The drawings of the workspace, the one that was changed last first. There is always one.",
		Tags:        []string{"whiteboard"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/whiteboards", Name: "CreateDrawing",
		Description: "Make an empty drawing. Without a name it gets a number.",
		Tags:        []string{"whiteboard"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/whiteboards/{id}", Name: "GetDrawing",
		Description: "A drawing in the form of an Excalidraw file, or nothing when nothing was drawn yet. The ETag names its version.",
		Tags:        []string{"whiteboard"},
	},
	{
		Method: http.MethodPut, Pattern: InWorkspace + "/whiteboards/{id}", Name: "SaveDrawing",
		Description: "Save a drawing. If-Match names the version that it was made from.",
		Tags:        []string{"whiteboard"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/whiteboards/{id}/beside", Name: "SaveDrawingBeside",
		Description: "Save another version of a drawing as one of its own. Its name is that of the drawing with a number. If-Match names the version that it goes on from.",
		Tags:        []string{"whiteboard"},
	},
	{
		Method: http.MethodPatch, Pattern: InWorkspace + "/whiteboards/{id}", Name: "RenameDrawing",
		Description: "Give a drawing another name.",
		Tags:        []string{"whiteboard"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/whiteboards/{id}", Name: "DeleteDrawing",
		Description: "Delete a drawing for good.",
		Tags:        []string{"whiteboard"},
	},

	// --- Projects ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/projects", Name: "ListProjects",
		Description: "The projects of the workspace: the first one, which has an empty ID, then the others by name, and the closed ones at the end.",
		Tags:        []string{"projects"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/projects", Name: "CreateProject",
		Description: "Make a project with a name and a goal.",
		Tags:        []string{"projects"},
	},
	{
		Method: http.MethodPatch, Pattern: InWorkspace + "/projects/{project}", Name: "ChangeProject",
		Description: "Change the name or the goal of a project, close it or open it again. \"first\" stands for the first one. A project with open tasks is not closed.",
		Tags:        []string{"projects"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/projects/{project}/lead", Name: "HandOnProject",
		Description: "Make another member of the team the lead of a project, by the ID of the person. The first project has none: the owner of the board leads it.",
		Tags:        []string{"projects"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/projects/{project}/work", Name: "MoveToProject",
		Description: "Have tasks, chats and notes belong to a project, all of them or none.",
		Tags:        []string{"projects"},
	},

	// --- Notes ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/notes", Name: "ListNotes",
		Description: "The notes of the workspace, the latest first. q keeps those that have every word of it.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/notes", Name: "CreateNote",
		Description: "Make a note with a title, a text and a transcript, each of which can be left out.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/notes/{note}", Name: "GetNote",
		Description: "A note with what was proposed in it and what became of that.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodPut, Pattern: InWorkspace + "/notes/{note}", Name: "SaveNote",
		Description: "Replace the title and the text of a note, unless it is not the named version any more.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/notes/{note}", Name: "DeleteNote",
		Description: "Delete a note with its files, for everybody who it is shared with; with ?if=empty only one that has nothing in it.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/notes/{note}/share", Name: "ShareNote",
		Description: "Have everybody on the board of the team read a note and write in it.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/notes/{note}/share", Name: "TakeNoteBack",
		Description: "End that a note is shared, by whoever shared it or the owner of the board.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/notes/{note}/transcript", Name: "GetNoteTranscript",
		Description: "Who said what in a note.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/notes/{note}/transcript", Name: "AddNoteTranscript",
		Description: "Add a transcript to a note: plain text, .vtt or .srt.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/notes/{note}/brief", Name: "WriteNoteBrief",
		Description: "Have an agent without tools write a brief about the event of a note. The answer comes at once.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/notes/{note}/sound", Name: "RecordNote",
		Description: "Begin to record a note.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodPut, Pattern: InWorkspace + "/notes/{note}/sound/{side}", Name: "AddNoteSound",
		Description: "Write samples of the side me or others (16 bits, 16,000 a second) into the recording ?recording=, beginning with sample ?at=.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/notes/{note}/sound/stop", Name: "EndNoteRecording",
		Description: "End a recording and have it written down. Without its ID, that is the one that goes on.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/notes/{note}/sound/transcribe", Name: "HearNote",
		Description: "Have the sound of a note written down that was not, or not all of it. The answer comes at once.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/notes/{note}/sound", Name: "PlayNoteSound",
		Description: "The sound of a note as a WAV file with both sides in it, while it is kept. A part of it can be asked for.",
		Tags:        []string{"notes"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/notes/{note}/sound", Name: "DeleteNoteSound",
		Description: "Delete the sound of a note. Its transcript stays.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/notes/{note}/write-up", Name: "WriteUpNote",
		Description: "Have an agent without tools write a note up. The answer comes at once.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/notes/{note}/proposals/{proposal}/task", Name: "AcceptProposal",
		Description: "Make a task in the backlog of what a note proposes, once.",
		Tags:        []string{"notes"},
	},
	{
		Method: http.MethodPut, Pattern: InWorkspace + "/notes/{note}/proposals/{proposal}", Name: "DismissProposal",
		Description: "Put aside what a note proposes, or take it back.",
		Tags:        []string{"notes"},
	},

	// --- Git workspace operations ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping", Name: "GetShipping",
		Description: "Where the accepted work is, for all repositories of the workspace: on its way to the branch, on it with its checks, and released.",
		Tags:        []string{"shipping"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/proposals", Name: "GetShippingProposals",
		Description: "How the repositories of the workspace say that they ship, and the organization that sees it, where that differs from what is chosen.",
		Tags:        []string{"shipping"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/changes", Name: "GetShippingChanges",
		Description: "A part of what came with a release of a repository, or without one of what is not released, newest first and the commits of a task together: who accepted it and what had looked at it. from is the commit that the part begins with. It can be only what no person accepted, what was not tested, what a rule did not count for, or what has no record.",
		Tags:        []string{"shipping"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/releases", Name: "GetShippingReleases",
		Description: "The releases of a repository that came before the one with the tag before, newest first.",
		Tags:        []string{"shipping"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/commit", Name: "GetCommit",
		Description: "The change that ended with a commit of a repository: its message, who accepted it, what had looked at it, and its patch.",
		Tags:        []string{"shipping"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/rules/holders", Name: "GetRuleHolders",
		Description: "Which of the rules of the organization the host of the repositories holds as well, among those that it can hold.",
		Tags:        []string{"shipping"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/issues", Name: "ListIssues",
		Description: "The open issues for the workspace: of its repositories on GitHub and of the teams in Linear, with the task that was made for each. What could not be read is named with the reason.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/issues/text", Name: "GetIssueText",
		Description: "The prompt of a task for the issue at an address (url), or in Linear of a name such as ENG-123 (name), and what the task is then about.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/production", Name: "GetProduction",
		Description: "What is wrong with the released app, as the sources of the workspace say it: with the release and the tasks that it can come from, and the task that repairs it.",
		Tags:        []string{"production"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/production/sources", Name: "ConnectProduction",
		Description: "Connect an address, Sentry or a command that says what is wrong. It is asked once before it is kept, and no answer has its key.",
		Tags:        []string{"production"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/production/sources/{source}", Name: "ForgetProduction",
		Description: "Take a source away, with its key.",
		Tags:        []string{"production"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/production/sources/{source}/errors/{error}", Name: "GetProductionError",
		Description: "All that is known about an error, with the prompt of a task that repairs it.",
		Tags:        []string{"production"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/production/sources/{source}/errors/{error}/aside", Name: "PutErrorAside",
		Description: "Hide an error until it happens in a newer release.",
		Tags:        []string{"production"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/hooks", Name: "ListHookFiles",
		Description: "The hooks that the repositories of the workspace bring in wallfacer.yaml, whether the person has allowed them, and those of the version that they allowed last.",
		Tags:        []string{"workspaces"},
	},
	{
		Method: http.MethodPut, Pattern: InWorkspace + "/hooks/trust", Name: "AnswerHookFile",
		Description: "Allow a version of the hooks that a repository brings, or never any of them. 409 when the file has changed since it was read.",
		Tags:        []string{"workspaces"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/hooks/proposals", Name: "FindHooks",
		Description: "The hooks that the files of the workspace call for, such as the installation of the packages. None runs before it is saved with the workspace.",
		Tags:        []string{"workspaces"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/previews/proposals", Name: "FindPrograms",
		Description: "The programs that the repositories of the workspace say they have. None runs before it is saved with the workspace and started.",
		Tags:        []string{"previews"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/previews/{of}", Name: "StartPreview",
		Description: "Start the programs of the workspace in the working copy of a task, or with the word folder in the folders as they are. A preview that is there starts again. Its state comes with the tasks, as the event previews.",
		Tags:        []string{"previews"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/previews/{of}", Name: "StopPreview",
		Description: "End a preview with everything that it started.",
		Tags:        []string{"previews"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/previews/{of}/output", Name: "PreviewOutput",
		Description: "What a program of a preview prints, as text, until it ends.",
		Tags:        []string{"previews"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/release", Name: "GetReleaseDraft",
		Description: "What a release of a commit begins with: the version that follows from its changes, and a line of notes for each piece of work. A release without a person has the same.",
		Tags:        []string{"shipping"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/shipping/release", Name: "MakeRelease",
		Description: "Make a release of a commit with a tag, or with the command of the repository. The answer comes when it is made.",
		Tags:        []string{"shipping"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/runs", Name: "ReleaseRuns",
		Description: "What the push of the version tag started on GitHub.",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/hooks", Name: "ListReleasedHooks",
		Description: "The runs of the hooks after the releases of the repository in ?folder=, the oldest first.",
		Tags:        []string{"shipping"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/hooks/{run}/output", Name: "ServeReleasedHookOutput",
		Description: "What a run of a hook after a release has printed, as text. While it runs, it is followed.",
		Tags:        []string{"shipping"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/shipping/hooks/{run}/again", Name: "RunReleasedHookAgain",
		Description: "Run a hook again on the release after which it ran.",
		Tags:        []string{"shipping"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/checks", Name: "ShippingChecks",
		Description: "The checks of a commit in a folder of the workspace, those that failed first. pull is the number of its pull request, if any.",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/checks/{job}/log", Name: "ShippingCheckLog",
		Description: "The end of the log of a check in Actions, up to its last error.",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/shipping/checks/{job}/rerun", Name: "RunCheckAgain",
		Description: "Run a check in Actions once more.",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/reviews", Name: "ShippingReviews",
		Description: "What was written about an open pull request, by its folder and number: reviews with their comments on lines and the replies, and comments below it.",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/shipping/reviews/answer", Name: "AnswerReview",
		Description: "Answer a comment of a review in its thread, or write below the pull request.",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/review", Name: "PullToReview",
		Description: "An open pull request with its text and its changes, for a review. Its commits are fetched when they are not here.",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/shipping/review/reading", Name: "PullReading",
		Description: "What agents found in a pull request, or how far they are.",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/shipping/review/reading", Name: "ReadPull",
		Description: "Have agents read an open pull request. Nothing of it is posted.",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/shipping/review", Name: "PostReview",
		Description: "Post a review in the name of the person, on the commit that the person has seen.",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/shipping/merge", Name: "MergePull",
		Description: "Merge an open pull request now, when it is ready, or through the merge queue. It is refused when the pull request has a newer commit than the request names.",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/shipping/tell", Name: "TellOfPull",
		Description: "Tell the agent of a task what its pull request needs: failed checks, a conflict, reviews",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/shipping/continue", Name: "ContinuePull",
		Description: "Make a task that goes on with the pull request of somebody else: failed checks, a conflict, reviews",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/shipping/repair", Name: "RepairBranch",
		Description: "Have an agent repair a branch whose checks fail, in the task it comes from or in a new one",
		Tags:        []string{"shipping", "github"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/git/status", Name: "GitStatus",
		Description: "Git status for all mounted workspaces.",
		Tags:        []string{"git"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/git/stream", Name: "GitStatusStream",
		Description: "SSE stream of git status updates for all workspaces.",
		Tags:        []string{"git"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/git/sync", Name: "GitSyncWorkspace",
		Description: "Bring the branch of a folder and its upstream together: fetch, rebase, push. An agent resolves conflicts; when a person has to look at the result, a task waits for them.",
		Tags:        []string{"git"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/git/line-questions", Name: "GetLineQuestions",
		Description: "The repositories in which no accepted work lands, because a person has to decide about their branch or their remote does not answer.",
		Tags:        []string{"git"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/git/line-questions", Name: "SettleLineQuestion",
		Description: "Have accepted work land in a repository again: bring the branch and that of the remote together, or ask the remote once more.",
		Tags:        []string{"git"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/git/rebase-on-main", Name: "GitRebaseOnMain",
		Description: "Fetch origin/<main> and rebase the current branch on top.",
		Tags:        []string{"git"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/git/branches", Name: "GitBranches",
		Description: "List branches for a workspace.",
		Tags:        []string{"git"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/git/checkout", Name: "GitCheckout",
		Description: "Switch a workspace to a different branch.",
		Tags:        []string{"git"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/git/create-branch", Name: "GitCreateBranch",
		Description: "Create and check out a new branch in a workspace.",
		Tags:        []string{"git"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/git/open-folder", Name: "OpenFolder",
		Description: "Open a workspace directory in the OS file manager.",
		Tags:        []string{"git"},
	},

	// --- Usage & statistics ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/stats", Name: "GetStats",
		Description: "Task status and workspace cost statistics. Optional ?workspace=<repo-root-path> restricts aggregation to tasks for that workspace (400 if no tasks match).",
		Tags:        []string{"stats"},
	},

	// --- Task collection (no {id}) ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks", Name: "ListTasks",
		Description: "List the live tasks, and with include_archived=true the archived ones as well.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/stream", Name: "StreamTasks",
		Description: "SSE stream of the tasks of a workspace: a snapshot of the live ones, then each change, and how many tasks run and wait in every workspace of the caller.",
		Tags:        []string{"tasks"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks", Name: "CreateTask",
		Description: "Create a new task in the backlog.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/batch", Name: "BatchCreateTasks",
		Description: "Create multiple tasks atomically with symbolic dependency wiring.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/archived", Name: "ListArchivedTasks",
		Description: "A page of the archived tasks, the last one first: before, limit, q, status and project choose which.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/behind", Name: "ListTasksBehind",
		Description: "How many commits the base branches are ahead of each waiting or failed task that is not up to date.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/sizes", Name: "ListTaskSizes",
		Description: "How many files and lines each task has changed. Tasks without a change are left out.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/to-look-at", Name: "ListTasksToLookAt",
		Description: "The changes of each waiting task that a person looks at before they land.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/search", Name: "SearchTasks",
		Description: "Search tasks, archived ones included: #tag, #\"two words\", and words that all have to match.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/archive-done", Name: "ArchiveAllDone",
		Description: "Archive finished tasks: all of them, or those among ids. Answers the ids it archived.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/unarchive", Name: "UnarchiveTasks",
		Description: "Take the tasks named in ids out of the archive. Answers the ids it took out.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/summaries", Name: "ListSummaries",
		Description: "List immutable task summaries for completed tasks (cost dashboard, no full task.json read).",
		Tags:        []string{"tasks", "stats"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/deleted", Name: "ListDeletedTasks",
		Description: "List deleted tasks that can still be restored, with deleted_at and purge_at.",
		Tags:        []string{"tasks"},
	},

	// --- Task instance operations (require {id}) ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}", Name: "GetTask",
		Description: "Read one task, whether it is live, archived or deleted.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/move", Name: "MoveTask",
		Description: "Put a backlog task right after another one, or first when after is null.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPatch, Pattern: InWorkspace + "/tasks/{id}", Name: "UpdateTask",
		Description: "Update task fields: status (incl. status=cancelled, which kills the worker and cleans worktrees), prompt, budget, sandbox, dependencies, fresh_start, archived (true/false), deleted=false (restore). was has the prompt and the criteria that a new text was written for: with another one in its place the answer is 409 task_text_changed, and details has the present text.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/tasks/{id}", Name: "DeleteTask",
		Description: "Soft-delete a task (tombstone); data retained within retention window.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/events", Name: "GetEvents",
		Description: "Task event timeline (state changes, outputs, messages, errors).",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/feedback", Name: "SubmitFeedback",
		Description: "Write to a task. One that waits or has failed goes on with the message (resumed), and any other that is not over reads it with its next turn (waits).",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/tasks/{id}/messages/{message}", Name: "TakeMessageBack",
		Description: "Remove a message that the agent of a task has not been given yet.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/evidence", Name: "GetEvidence",
		Description: "The requirements of a task and what its agents have shown for each: the name of a picture, or a command with what it has printed. One that was not checked has by=none. old is set when files have changed since.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/evidence/{file}", Name: "ServeEvidence",
		Description: "A picture that an agent has shown for a requirement.",
		Tags:        []string{"tasks", "files"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/comments", Name: "ListTaskComments",
		Description: "The comments on what a task has changed, with where their lines are now.",
		Tags:        []string{"comments"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/comments", Name: "BeginTaskComment",
		Description: "Comment on lines of what a task has changed. The agent gets it with a message.",
		Tags:        []string{"comments"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/comments/{thread}", Name: "AnswerTaskComment",
		Description: "Write below a comment on what a task has changed.",
		Tags:        []string{"comments"},
	},
	{
		Method: http.MethodPatch, Pattern: InWorkspace + "/tasks/{id}/comments/{thread}", Name: "ChangeTaskComment",
		Description: "Resolve a comment on what a task has changed or open it again, or change the text of one that the agent does not have yet.",
		Tags:        []string{"comments"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/remarks", Name: "AnswerRemarks",
		Description: "Write to those who see the task on the page of their organization. Its agent is not told of it.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/remarks/read", Name: "ReadRemarks",
		Description: "Say that the person has seen what others said about the task.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/seen", Name: "SeeTaskText",
		Description: "Say that the person has read a text of the task that somebody else has changed. Until then it does not start by itself.",
		Tags:        []string{"tasks", "team"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/stop", Name: "StopTurn",
		Description: "End the present turn of a task. Its agent then reads the messages that wait, and without any the task waits for its person. With wait, it waits for its person in any case.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/done", Name: "CompleteTask",
		Description: "Accept the work of a waiting task, so that it lands when it is its turn. A commit message may come along, that it goes into a pull request, and that the changes of the person are committed first that kept it from being merged.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/take-out", Name: "TakeOutTask",
		Description: "Take accepted work out of the line, before it is published. The task waits for its person again.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/take-back", Name: "TakeBackTask",
		Description: "Make a task that undoes what this one has landed. It lands at once, unless later work has changed the same files: then its agent starts.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/resume", Name: "ResumeTask",
		Description: "Resume a failed or waiting task using its existing session.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/sync", Name: "SyncTask",
		Description: "Rebase task worktrees onto the latest default branch.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/hooks", Name: "ReviewTask",
		Description: "Has other agents review the work of a waiting task by the method in the body.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/tasks/{id}/hooks/{run}/again", Name: "RunHookAgain",
		Description: "Runs a hook of a task again: of a waiting one, if it ran when the agent was done or is its review, or else if it ran after the work had landed.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/hooks/{run}/verdict", Name: "GetVerdict",
		Description: "What a review of a task has found: the vote of each reviewer, and the faults.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/commits", Name: "TaskCommits",
		Description: "Read preserved task commits and patches across feedback turns and retries.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/diff", Name: "TaskDiff",
		Description: "Git diff of task worktrees versus the default branch.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/shipping", Name: "TaskShipping",
		Description: "How far the work of a task has come in each repository, from its pull request to its release.",
		Tags:        []string{"tasks", "shipping"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/pr", Name: "TaskPRStatus",
		Description: "The open GitHub pull request of the task's branch, or null, in each repository that it has changed, and whether one can be asked for.",
		Tags:        []string{"tasks", "github"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/logs", Name: "StreamLogs",
		Description: "Transcript of a task as text: the saved turns, then the running one live.",
		Tags:        []string{"tasks"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/hooks/{run}/output", Name: "ServeHookOutput",
		Description: "What a run of a hook has printed, as text. While it runs, it is followed. With ?answer= it is what one of several agents has answered.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/turn-usage", Name: "GetTurnUsage",
		Description: "Per-turn token usage breakdown for a task.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/spans", Name: "GetTaskSpans",
		Description: "Span timing statistics for a task.",
		Tags:        []string{"tasks"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/tasks/{id}/oversight", Name: "GetOversight",
		Description: "Oversight summary for a task. ?phase=test selects the one of the tests that agents of their own ran in earlier versions.",
		Tags:        []string{"tasks"},
	},

	// --- File explorer ---

	{
		Method: http.MethodGet, Pattern: InWorkspace + "/explorer/tree", Name: "ExplorerTree",
		Description: "List one level of a workspace directory.",
		Tags:        []string{"explorer"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/explorer/stream", Name: "ExplorerStream",
		Description: "SSE stream of file tree change notifications for workspace directories.",
		Tags:        []string{"explorer"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/explorer/file", Name: "ExplorerReadFile",
		Description: "Read file contents from a workspace.",
		Tags:        []string{"explorer"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/explorer/blame", Name: "ExplorerBlame",
		Description: "The commits that changed the lines of a file last. It has no lines for a file that git does not track.",
		Tags:        []string{"explorer"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/explorer/page", Name: "ExplorerPage",
		Description: "The address at which a browser shows a web page that is a file of a workspace.",
		Tags:        []string{"explorer"},
	},
	{
		Method: http.MethodPut, Pattern: InWorkspace + "/explorer/file", Name: "ExplorerWriteFile",
		Description: "Write file contents to a workspace.",
		Tags:        []string{"explorer"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/explorer/entry", Name: "ExplorerCreate",
		Description: "Make an empty file or folder in a folder of the workspace. Answers 409 when the name is taken.",
		Tags:        []string{"explorer"},
	},
	{
		Method: http.MethodPatch, Pattern: InWorkspace + "/explorer/entry", Name: "ExplorerRename",
		Description: "Give a file or folder another name in the same folder. Answers 409 when the name is taken.",
		Tags:        []string{"explorer"},
	},
	{
		Method: http.MethodDelete, Pattern: InWorkspace + "/explorer/entry", Name: "ExplorerDelete",
		Description: "Delete the file or folder at ?path= for good. A folder that is not empty needs ?contents=true.",
		Tags:        []string{"explorer"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/explorer/file/stream", Name: "ExplorerFileStream",
		Description: "SSE stream that notifies when a single watched file's contents change.",
		Tags:        []string{"explorer"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/explorer/task-prompts", Name: "ExplorerTaskPrompts",
		Description: "List backlog (and optionally waiting) tasks as virtual entries for the workspace explorer Task Prompts section.",
		Tags:        []string{"explorer"},
	},

	// --- Sign-in to an account ---

	{
		Method: http.MethodPost, Pattern: "/api/auth/{account}/start", Name: "StartSignIn",
		Description: "Have the program of an account (claude or openai) sign the person in, in the browser of this computer.",
		Tags:        []string{"auth"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/auth/{account}/status", Name: "SignInStatus",
		Description: "Return with what the agents of an account get in to it, and how far a sign-in is that was begun here.",
		Tags:        []string{"auth"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/auth/{account}/cancel", Name: "CancelSignIn",
		Description: "End a sign-in to an account that is under way.",
		Tags:        []string{"auth"},
	},

	// --- Latere.ai sign-in ---

	{
		Method: http.MethodGet, Pattern: "/login", Name: "Login",
		Description: "Redirect to the latere.ai auth service to begin sign-in.",
		Tags:        []string{"login"},
	},
	{
		Method: http.MethodGet, Pattern: "/callback", Name: "Callback",
		Description: "OAuth2 authorization-code callback; signs this computer in.",
		Tags:        []string{"login"},
	},
	{
		Method: http.MethodPost, Pattern: "/logout", Name: "Logout",
		Description: "End the sign-in of this computer, and return {redirect} to the sign-out of the auth service.",
		Tags:        []string{"login"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/me", Name: "AuthMe",
		Description: "Return who is signed in on this computer, or 204 when nobody is.",
		Tags:        []string{"login"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/auth/device/start", Name: "AuthDeviceStart",
		Description: "Local-mode RFC 8628 device-code: start a sign-in flow and return the user code + verification URI.",
		Tags:        []string{"login"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/auth/device/poll", Name: "AuthDevicePoll",
		Description: "Poll the in-flight local-mode device-code flow; returns {status: idle|pending|done|denied|expired}.",
		Tags:        []string{"login"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/auth/device/cancel", Name: "AuthDeviceCancel",
		Description: "Cancel the in-flight local-mode device-code flow.",
		Tags:        []string{"login"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/schedule", Name: "GetSchedule",
		Description: "The calendars of the person and the events between ?from= and ?to=, each with what is planned for it.",
		Tags:        []string{"schedule"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/schedule/search", Name: "SearchSchedule",
		Description: "The events with every word of ?q= in their title, their place or their people, or all of them without it: at most 50 from a year back to a year ahead, those that are coming first, and one of each series.",
		Tags:        []string{"schedule"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/schedule/stream", Name: "StreamSchedule",
		Description: "SSE: says when the schedule has changed.",
		Tags:        []string{"schedule"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodGet, Pattern: "/api/schedule/events/{id}", Name: "GetEvent",
		Description: "An event as it can be changed, with how it repeats: one that the person made here or one of ?calendar=, and the whole series of it with ?series=true.",
		Tags:        []string{"schedule"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/schedule/events", Name: "CreateEvent",
		Description: "Make an event, once or at a time of day again and again, here or in a connected calendar that can be written to.",
		Tags:        []string{"schedule"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/schedule/events/{id}", Name: "UpdateEvent",
		Description: "Change an event that was made here or one of a connected calendar, unless it was changed elsewhere since it was read.",
		Tags:        []string{"schedule"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/schedule/events/{id}", Name: "DeleteEvent",
		Description: "Delete an event that was made here, or with ?occurrence= take one out of its series. One of ?calendar= has to be in the state ?version=.",
		Tags:        []string{"schedule"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/schedule/plan", Name: "PlanEvent",
		Description: "Set what should happen at an event or at each of a series. An empty plan takes the old one away.",
		Tags:        []string{"schedule"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/notes/event", Name: "OpenEventNote",
		Description: "The note of an event of the schedule, which is named by its calendar, its uid and its start. It is made when there is none.",
		Tags:        []string{"schedule", "notes"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/inbox", Name: "GetInbox",
		Description: "What goes no further without the person, over all their workspaces, the newest first. It asks no host: that of the open workspace is asked by GET /shipping.",
		Tags:        []string{"inbox"},
	},
	{
		Method: http.MethodGet, Pattern: InWorkspace + "/inbox-sources", Name: "GetInboxSources",
		Description: "From where issues and errors come to the Inbox of a workspace, and what is done with them: nothing (off), an agent writes a task and the person decides (ask), or the task is created (create).",
		Tags:        []string{"inbox"},
	},
	{
		Method: http.MethodPut, Pattern: InWorkspace + "/inbox-sources/{source}", Name: "UpdateInboxSource",
		Description: "Change the choice for one source, the label of its issues, or both. The first label sets the source to ask. Answers with all sources.",
		Tags:        []string{"inbox"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/inbox-events/task", Name: "CreateFromEvent",
		Description: "Put the task for an issue or an error of the Inbox into the backlog. A second request answers with the same task.",
		Tags:        []string{"inbox"},
	},
	{
		Method: http.MethodPost, Pattern: InWorkspace + "/inbox-events/ignore", Name: "IgnoreEvent",
		Description: "Take an issue or an error out of the Inbox without a task. An error comes back when it happens in a newer release.",
		Tags:        []string{"inbox"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/notices", Name: "GetNotices",
		Description: "What the person was told in the last two weeks, the newest first and at most fifty.",
		Tags:        []string{"inbox"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/notices/stream", Name: "StreamNotices",
		Description: "SSE: what the person should know now. ?shows=true for a page that can show it while the person looks at something else.",
		Tags:        []string{"schedule"},
		KeyInURL:    true,
	},
	{
		Method: http.MethodPost, Pattern: "/api/notices/used", Name: "SayUsed",
		Description: "Say that a person uses the console now. A notice that comes before this goes nowhere else; one after which nobody has for two minutes goes to Slack.",
		Tags:        []string{"schedule"},
	},

	// --- Other devices of the person ---

	{
		Method: http.MethodGet, Pattern: "/api/devices", Name: "ListDevices",
		Description: "The other devices that may use the console, and the addresses under which they may find this computer.",
		Tags:        []string{"devices"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/devices/way", Name: "ChooseDeviceWay",
		Description: "Choose which address the devices use, or enter one.",
		Tags:        []string{"devices"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/devices/code", Name: "OfferDeviceCode",
		Description: "Make a code that lets one device in within ten minutes. The one before ends.",
		Tags:        []string{"devices"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/devices/connect", Name: "ConnectDevice",
		Description: "Let the device that asks in for a code. Its key comes as a cookie. Needs no key.",
		Tags:        []string{"devices"},
		Open:        true,
	},
	{
		Method: http.MethodDelete, Pattern: "/api/devices/{id}", Name: "RemoveDevice",
		Description: "Shut a device out. What it has open ends at once.",
		Tags:        []string{"devices"},
	},

	// --- The agent at latere.ai ---

	{
		Method: http.MethodPut, Pattern: "/api/latere/connection", Name: "ConnectLatere",
		Description: "Keep this computer connected to latere.ai while the server runs, or stop to. The first time it answers with the terms, and nothing has changed: send their consent with the request again.",
		Tags:        []string{"latere"},
	},

	// --- Slack ---

	{
		Method: http.MethodGet, Pattern: "/api/slack", Name: "SlackConnection",
		Description: "The connection to Slack: whether there is one, and whether Slack still takes what is sent.",
		Tags:        []string{"slack"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/slack", Name: "SlackConnect",
		Description: "Connect to Slack with the address of an incoming webhook. A first message is sent at once, and the address is kept as a secret when Slack takes it.",
		Tags:        []string{"slack"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/slack", Name: "SlackDisconnect",
		Description: "Delete the address of the webhook.",
		Tags:        []string{"slack"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/calendars", Name: "GetCalendars",
		Description: "The calendars that the person has connected, with when they were read and why they could not be, and what is being connected.",
		Tags:        []string{"calendars"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/calendars/addresses", Name: "AddCalendarAddress",
		Description: "Connect the calendar at an address (iCalendar). It is read first, and is not connected when that fails.",
		Tags:        []string{"calendars"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/calendars/mac", Name: "ConnectMacCalendars",
		Description: "Have macOS ask whether the calendars of this Mac may be read. GetCalendars says what the person answered.",
		Tags:        []string{"calendars"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/calendars/google", Name: "ConnectGoogleCalendars",
		Description: "Get the page on which the person connects a Google account. GetCalendars says when they did.",
		Tags:        []string{"calendars"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/calendars/google/app", Name: "SetGoogleApp",
		Description: "Set the app at Google to connect through. Without a client ID there is none any more.",
		Tags:        []string{"calendars"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/calendars/connecting", Name: "CancelCalendars",
		Description: "Give up what is being connected, or forget why it did not work.",
		Tags:        []string{"calendars"},
	},
	{
		Method: http.MethodPatch, Pattern: "/api/calendars/accounts/{id}", Name: "UpdateCalendarAccount",
		Description: "Give an account another name, and say which of its calendars are hidden.",
		Tags:        []string{"calendars"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/calendars/accounts/{id}", Name: "RemoveCalendarAccount",
		Description: "Forget an account with its events, and end its connection.",
		Tags:        []string{"calendars"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/calendars/accounts/{id}/changes", Name: "AllowCalendarChanges",
		Description: "Get the page on which the person allows changes in a Google account that is only read. GetCalendars says when they did.",
		Tags:        []string{"calendars"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/calendars/reload", Name: "ReloadCalendars",
		Description: "Read all calendars now. The answer comes when that is done.",
		Tags:        []string{"calendars"},
	}, {
		Method: http.MethodGet, Pattern: "/api/speech", Name: "GetSpeech",
		Description: "What the person chose to write down what is said, what there is on this computer for it, and why it does not work.",
		Tags:        []string{"speech"},
	},
	{
		Method: http.MethodPatch, Pattern: "/api/speech", Name: "UpdateSpeech",
		Description: "Choose who writes down what is said, in which language, and how long sound is kept. What is left out stays.",
		Tags:        []string{"speech"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/speech/service", Name: "SetSpeechService",
		Description: "Set the address, the model and the key of a service that writes down what is said. Without a key, the one of the same address stays.",
		Tags:        []string{"speech"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/speech/service", Name: "ForgetSpeechService",
		Description: "Forget the service with its key.",
		Tags:        []string{"speech"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/speech", Name: "Dictate",
		Description: "The text of what somebody says: samples of 16 bits, 16,000 a second, for at most 5 minutes. Nothing of it is kept.",
		Tags:        []string{"speech"},
	}, {
		Method: http.MethodGet, Pattern: "/api/backup", Name: "GetBackup",
		Description: "The folder for backups, whether there is one each day, when the last one was made, and why the latest try has failed.",
		Tags:        []string{"backup"},
	},
	{
		Method: http.MethodPatch, Pattern: "/api/backup", Name: "UpdateBackup",
		Description: "Choose the folder for backups, or turn the daily ones on or off. What is left out stays.",
		Tags:        []string{"backup"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/backup", Name: "MakeBackup",
		Description: "Make a backup in the chosen folder. The answer comes before it is done; GetBackup says how it went.",
		Tags:        []string{"backup"},
	}, {
		Method: http.MethodGet, Pattern: "/api/storage", Name: "GetStorage",
		Description: "What the working copies of the tasks take on the disk, and how many tasks have files that can be deleted now.",
		Tags:        []string{"tasks"},
	}, {
		Method: http.MethodDelete, Pattern: "/api/storage", Name: "FreeStorage",
		Description: "Delete the files of all working copies that nothing works with, until something needs them again. What the tasks have changed is kept.",
		Tags:        []string{"tasks"},
	}, {
		Method: http.MethodGet, Pattern: "/api/github", Name: "GitHubConnection",
		Description: "The connection to GitHub: whether an app is set, the connected account, and the code that waits for the person.",
		Tags:        []string{"github"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/github/connect", Name: "GitHubConnect",
		Description: "Get a code that the person enters on GitHub to connect their account. GitHubConnection says when they did.",
		Tags:        []string{"github"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/github", Name: "GitHubDisconnect",
		Description: "Delete the connection to GitHub, and the code that waits.",
		Tags:        []string{"github"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/github/app", Name: "SetGitHubApp",
		Description: "Set the GitHub App to connect through, and the address of a GitHub Enterprise Server. Without a client ID the public app is used.",
		Tags:        []string{"github"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/linear", Name: "LinearConnection",
		Description: "The connection to Linear: whether there is a key, and whose it is.",
		Tags:        []string{"linear"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/linear", Name: "LinearConnect",
		Description: "Connect to Linear with a personal key. It is tried at once and kept as a secret when Linear accepts it.",
		Tags:        []string{"linear"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/linear", Name: "LinearDisconnect",
		Description: "Delete the key for Linear.",
		Tags:        []string{"linear"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/linear/teams", Name: "ListLinearTeams",
		Description: "The teams in Linear that the person is in.",
		Tags:        []string{"linear"},
	},
}
