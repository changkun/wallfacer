// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package apicontract

import (
	"net/http"
	"slices"
	"strings"
)

// ofComputers is the tag of the routes that computers ask for and no client does. They
// begin with /api/edge, and who asks is said by the token that a computer got when it joined.
const ofComputers = "edge"

// ForClients reports whether a client asks for the route, and not only a computer that has
// joined the server.
func (r Route) ForClients() bool { return !slices.Contains(r.Tags, ofComputers) }

// FromComputer is the name of the route by which a computer asks the same as a client does
// with the route of this name.
func FromComputer(name string) string { return name + "FromComputer" }

// onServer is in the order of the addresses, and those for computers are last.
var onServer = slices.Concat(ofPeople, ofBoards, ofOrganizations, toSignIn, fromComputers(ofBoards), toJoin)

// fromComputers returns the routes at which computers ask the same as a client. They have
// another address, because a computer says in its own way who asks, and of which organization
// it is.
func fromComputers(routes []Route) []Route {
	same := slices.Clone(routes)
	for i, r := range same {
		same[i].Pattern = "/api/edge" + strings.TrimPrefix(r.Pattern, inOrganization)
		same[i].Name = FromComputer(r.Name)
		same[i].Tags = append(slices.Clone(r.Tags), ofComputers)
	}
	return same
}

// inOrganization is how the address of every route about an organization starts.
const inOrganization = "/api/o/{org}"

var ofPeople = []Route{
	{
		Method: http.MethodGet, Pattern: "/api/connect/{code}", Name: "GetWaitingComputer",
		Description: "The name of the computer that shows this code and waits to join.",
		Tags:        []string{"computers"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/connect/{code}", Name: "ConfirmComputer",
		Description: "Let the computer that shows this code join one of the organizations of the person.",
		Tags:        []string{"computers"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/invitations/{secret}", Name: "GetInvitation",
		Description: "Which organization an invitation is for, by the secret in its address.",
		Tags:        []string{"organizations"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/invitations/{secret}", Name: "AcceptInvitation",
		Description: "Become a member of the organization that an invitation is for.",
		Tags:        []string{"organizations"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/me/computers", Name: "ListComputers",
		Description: "List the computers on which the person has joined this server.",
		Tags:        []string{"computers"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/me/computers/{id}", Name: "RemoveComputer",
		Description: "Take a computer of the person away. Its token no longer counts.",
		Tags:        []string{"computers"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/me/identities", Name: "ListIdentities",
		Description: "List the ways in which the person can sign in.",
		Tags:        []string{"account"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/me/identities", Name: "AddIdentity",
		Description: "Begin to add a way to sign in, and return the address at which the browser goes on.",
		Tags:        []string{"account"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/me/identities/{id}", Name: "RemoveIdentity",
		Description: "Remove a way to sign in. The last one stays.",
		Tags:        []string{"account"},
	},
	{
		Method: http.MethodPut, Pattern: "/api/me/organization", Name: "ChooseOrganization",
		Description: "Remember the organization that the person opened last.",
		Tags:        []string{"account"},
	},
	{
		Method: http.MethodGet, Pattern: "/api/me/profile", Name: "GetProfile",
		Description: "The person who is signed in, with their organizations.",
		Tags:        []string{"account"},
	},
	{
		Method: http.MethodPatch, Pattern: "/api/me/profile", Name: "RenamePerson",
		Description: "Change the name of the person.",
		Tags:        []string{"account"},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/me/sessions", Name: "SignOutEverywhere",
		Description: "Sign the person out in every browser.",
		Tags:        []string{"account"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/o", Name: "CreateOrganization",
		Description: "Create an organization, whose first owner is the person.",
		Tags:        []string{"organizations"},
	},
	{
		Method: http.MethodPatch, Pattern: inOrganization, Name: "RenameOrganization",
		Description: "Change the name of an organization.",
		Tags:        []string{"organizations"},
	},
	{
		Method: http.MethodGet, Pattern: inOrganization + "/board", Name: "StreamSharedWork",
		Description: "SSE stream of the workspaces that the computers of the members show, and of the members.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: inOrganization + "/board/remarks", Name: "SendRemark",
		Description: "Say something about a task that a computer shows. The answer comes when that computer has it.",
		Tags:        []string{"team"},
	},
}

// ofBoards are about the boards that a team shares. Clients and computers ask the same.
var ofBoards = []Route{
	{
		Method: http.MethodGet, Pattern: inOrganization + "/boards", Name: "ListBoards",
		Description: "List the boards of the organization that the person may see.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodDelete, Pattern: inOrganization + "/boards/{board}", Name: "TakeBoardDown",
		Description: "Remove a board with all that is on it. What its members work on stays on their computers.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodGet, Pattern: inOrganization + "/boards/{board}", Name: "GetBoard",
		Description: "What has changed on a board after the revision in ?after=, or all of it.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPatch, Pattern: inOrganization + "/boards/{board}", Name: "ChangeBoard",
		Description: "Give a board another name or another owner.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: inOrganization + "/boards/{board}/files", Name: "KeepBoardFile",
		Description: "Store the body as a file for a task of the board.",
		Tags:        []string{"team", "files"},
	},
	{
		Method: http.MethodGet, Pattern: inOrganization + "/boards/{board}/files/{file}", Name: "ServeBoardFile",
		Description: "A file that belongs to a task of the board.",
		Tags:        []string{"team", "files"},
	},
	{
		Method: http.MethodPost, Pattern: inOrganization + "/boards/{board}/tasks", Name: "WriteBoardTask",
		Description: "Add a task to the backlog of the board.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodDelete, Pattern: inOrganization + "/boards/{board}/tasks/{task}", Name: "WithdrawBoardTask",
		Description: "Take a task off the board that nobody works on.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodGet, Pattern: inOrganization + "/boards/{board}/tasks/{task}", Name: "GetBoardTask",
		Description: "A task of the board with its whole text and what was said about it.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPatch, Pattern: inOrganization + "/boards/{board}/tasks/{task}", Name: "EditBoardTask",
		Description: "Change the text of a task. It fails when somebody else has changed it meanwhile.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: inOrganization + "/boards/{board}/tasks/{task}/messages", Name: "SayOnBoardTask",
		Description: "Say something about a task of the board.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: inOrganization + "/boards/{board}/tasks/{task}/move", Name: "MoveBoardTask",
		Description: "Move a task to another place in the backlog of the board.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodPost, Pattern: inOrganization + "/boards/{board}/tasks/{task}/owner", Name: "ChangeBoardTaskOwner",
		Description: "Take a task of the board, let go of it, or give it to somebody.",
		Tags:        []string{"team"},
	},
}

var ofOrganizations = []Route{
	{
		Method: http.MethodGet, Pattern: inOrganization + "/boards/{board}/live", Name: "StreamBoard",
		Description: "SSE stream of a board: all of it, and then every change. It ends when the person no longer sees it.",
		Tags:        []string{"team"},
	},
	{
		Method: http.MethodGet, Pattern: inOrganization + "/invitations", Name: "ListInvitations",
		Description: "List the invitations that nobody has accepted yet.",
		Tags:        []string{"organizations"},
	},
	{
		Method: http.MethodPost, Pattern: inOrganization + "/invitations", Name: "Invite",
		Description: "Make an invitation, and return its address. It is shown only this once.",
		Tags:        []string{"organizations"},
	},
	{
		Method: http.MethodDelete, Pattern: inOrganization + "/invitations/{id}", Name: "WithdrawInvitation",
		Description: "Withdraw an invitation.",
		Tags:        []string{"organizations"},
	},
	{
		Method: http.MethodGet, Pattern: inOrganization + "/members", Name: "ListMembers",
		Description: "List the members of an organization with their roles.",
		Tags:        []string{"organizations"},
	},
	{
		Method: http.MethodDelete, Pattern: inOrganization + "/members/{person}", Name: "RemoveMember",
		Description: "Take a member out of the organization, or leave it.",
		Tags:        []string{"organizations"},
	},
	{
		Method: http.MethodPatch, Pattern: inOrganization + "/members/{person}", Name: "ChangeRole",
		Description: "Give a member another role.",
		Tags:        []string{"organizations"},
	},
	{
		Method: http.MethodGet, Pattern: inOrganization + "/rules", Name: "GetRules",
		Description: "The rules of the organization, and which computers have them.",
		Tags:        []string{"rules"},
	},
	{
		Method: http.MethodPut, Pattern: inOrganization + "/rules", Name: "ChangeRules",
		Description: "Change the rules. It fails when another owner has changed them meanwhile.",
		Tags:        []string{"rules"},
	},
	{
		Method: http.MethodGet, Pattern: inOrganization + "/shipping", Name: "GetOrganizationShipping",
		Description: "How the organization ships, or nothing when it leaves that to its members.",
		Tags:        []string{"organizations", "shipping"},
	},
	{
		Method: http.MethodPut, Pattern: inOrganization + "/shipping", Name: "ChangeOrganizationShipping",
		Description: "Say how the organization ships, or leave it to its members.",
		Tags:        []string{"organizations", "shipping"},
	},
	{
		Method: http.MethodGet, Pattern: inOrganization + "/spending", Name: "GetSpending",
		Description: "What members have spent in each month: all of them for an owner, and only themselves for others.",
		Tags:        []string{"organizations"},
	},
}

var toSignIn = []Route{
	{
		Method: http.MethodGet, Pattern: "/api/signin", Name: "ListSignInServices",
		Description: "List the services with which people can sign in here.",
		Tags:        []string{"login"},
	},
	{
		Method: http.MethodPost, Pattern: "/api/signout", Name: "SignOut",
		Description: "Sign the person out in this browser.",
		Tags:        []string{"login"},
	},
	{
		Method: http.MethodGet, Pattern: "/signin/{service}", Name: "BeginSignIn",
		Description: "Send the browser to a service to sign in.",
		Tags:        []string{"login"},
	},
	{
		Method: http.MethodGet, Pattern: "/signin/{service}/callback", Name: "EndSignIn",
		Description: "The address to which the service sends the browser back.",
		Tags:        []string{"login"},
	},
}

// toJoin are how a computer joins an organization, and what only a computer asks for.
var toJoin = []Route{
	{
		Method: http.MethodPost, Pattern: "/api/edge/join", Name: "AskToJoin",
		Description: "Ask to join. The answer has the code that a person confirms, and the secret for the token.",
		Tags:        []string{"computers", ofComputers},
	},
	{
		Method: http.MethodPost, Pattern: "/api/edge/token", Name: "FetchToken",
		Description: "Exchange the secret for a token once a person has confirmed the code. Until then the answer is empty.",
		Tags:        []string{"computers", ofComputers},
	},
	{
		Method: http.MethodGet, Pattern: "/api/edge", Name: "GetJoined",
		Description: "Who the computer belongs to, and which organization it has joined.",
		Tags:        []string{"computers", ofComputers},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/edge", Name: "LeaveServer",
		Description: "Leave the organization. The token no longer counts.",
		Tags:        []string{"computers", ofComputers},
	},
	{
		Method: http.MethodGet, Pattern: "/api/edge/shipping", Name: FromComputer("GetOrganizationShipping"),
		Description: "How the organization ships, or nothing when it leaves that to its members.",
		Tags:        []string{"organizations", "shipping", ofComputers},
	},
	{
		Method: http.MethodPut, Pattern: "/api/edge/rules", Name: "ExchangeRules",
		Description: "Say which rules the computer has and what its person has spent, and get the rules that hold.",
		Tags:        []string{"rules", ofComputers},
	},
	{
		Method: http.MethodPost, Pattern: "/api/edge/boards", Name: "ShareBoard",
		Description: "Share a board with whoever can read all of its repositories.",
		Tags:        []string{"team", ofComputers},
	},
	{
		Method: http.MethodPut, Pattern: "/api/edge/boards/keys", Name: "ShowBoardKeys",
		Description: "Show the keys that the computer has found at the hosts, and get the boards that they open.",
		Tags:        []string{"team", ofComputers},
	},
	{
		Method: http.MethodPut, Pattern: "/api/edge/boards/{board}/keys", Name: "RenewBoardKeys",
		Description: "Replace the keys of a board.",
		Tags:        []string{"team", ofComputers},
	},
	{
		Method: http.MethodPut, Pattern: "/api/edge/boards/{board}/tasks/{task}/status", Name: "ReportBoardTask",
		Description: "Say how far the work on a task is that runs on this computer.",
		Tags:        []string{"team", ofComputers},
	},
	{
		Method: http.MethodPut, Pattern: "/api/edge/boards/{board}/projects", Name: "PutBoardProject",
		Description: "Add a project to the board, or change it.",
		Tags:        []string{"team", "projects", ofComputers},
	},
	{
		Method: http.MethodPost, Pattern: "/api/edge/boards/{board}/projects/{project}/lead", Name: "HandOnBoardProject",
		Description: "Give a project of the board another lead.",
		Tags:        []string{"team", "projects", ofComputers},
	},
	{
		Method: http.MethodGet, Pattern: "/api/edge/boards/{board}/notes", Name: "ListBoardNotes",
		Description: "List the notes that are shared on the board, each with its version.",
		Tags:        []string{"team", "notes", ofComputers},
	},
	{
		Method: http.MethodGet, Pattern: "/api/edge/boards/{board}/notes/{note}", Name: "GetBoardNote",
		Description: "A note that is shared on the board.",
		Tags:        []string{"team", "notes", ofComputers},
	},
	{
		Method: http.MethodPut, Pattern: "/api/edge/boards/{board}/notes/{note}", Name: "PutBoardNote",
		Description: "Share a note on the board, or change it. It fails when somebody else has changed it meanwhile.",
		Tags:        []string{"team", "notes", ofComputers},
	},
	{
		Method: http.MethodDelete, Pattern: "/api/edge/boards/{board}/notes/{note}", Name: "TakeBoardNoteBack",
		Description: "Stop sharing a note on the board.",
		Tags:        []string{"team", "notes", ofComputers},
	},
}
