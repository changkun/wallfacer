---
title: "The Board of a Team"
status: complete
depends_on: []
affects:
  - internal/coordinator/
  - internal/live/
  - internal/server/
  - internal/store/
  - internal/edge/
  - internal/handler/
  - internal/workspace/
  - frontend/src/server/
  - frontend/src/task/
  - frontend/src/shell/
  - docs/guide/
effort: large
created: 2026-12-25
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# The Board of a Team

Who in the organization works on what, what waits for whom, and what has landed: one page
on the server, live from the computers of its members.

Step 6 of [Local Edge and Server](../local-edge-and-server.md). It settles that spec's
question 1 as suggested there: the truth about a task is on the edge that runs it.

A team has [one board that it shares](shared-board.md) instead since 2026-12-27. What this page describes stays for
workspaces that were shown before.

## Problem

People who work side by side with many agents see only their own board. Two of them can
have agents on the same thing without knowing. Work that waits for one person holds
others up, who have to ask. A server that people joined shows them their members and
nothing of what these do.

## What it is

The page of an organization gets two tabs. **Board** is the first, **Members** has what the
page had so far.

The board has the four columns of a person's own board, with the same names: Backlog, In
progress, Waiting, Done. A card says what the task is called, whose it is, in which
workspace, since when it stands like this, that it needs its person, and leads to its pull
requests. It can be narrowed to one person or one workspace. Done has what landed in the
last seven days.

Others can look, and write to the person about a task. They cannot start, stop
or change one. That stays with whoever runs it.

## Decisions

**A workspace is shown when its person says so, and not before.** *Show it to
&lt;organization&gt;* is a switch in the settings of the workspace. It is there once the
computer has joined a server, and off at first. Comments are shared from the moment of
joining, because whoever writes one writes it for others. The title of a task was written
for its owner, and can name a customer. So each workspace is a decision of its own, and one about this organization: the workspace
keeps to whom it is shown, and one that the computer joins later sees nothing. That is why
a computer is told the ID of its organization when it joins, which stays when an owner
gives the organization another name.

**Only who can read the code sees it.** A workspace is there for the members who can read each of
its repositories, and for nobody else, the owners of the organization included. How that is known is in
[Access follows the repository](shared-board.md#access-follows-the-repository), of which the first
way is in use. A workspace with a folder that has no address at a host is seen by its own
person only, since nobody else can be asked about it.

**The server keeps nothing.** It holds what a connected computer has sent last, in memory.
When the computer disconnects, its part is gone, and the page says whose computers it has
no word from. There is no table, no history and nothing to back up, and a person who
switches it off has taken everything back at that moment. A picture of a week ago would
also be wrong in the one thing that the page is for: what goes on now.

**Only named fields leave the computer.** They are copied one by one into a type of its own
(`coordinator.SharedTask`):

| Field | From | Why |
|---|---|---|
| ID | `Task.ID` | To tell tasks apart |
| Title | `Task.Title` | What the work is. **Never the beginning of the prompt**, which `Task.Label` falls back to. Without a title the card says "Untitled task" |
| Status | `Task.Status` | The column |
| Needs its person | what the notices ask, too | The one thing others wait for. Only that it does and not why: a reason can name files |
| Since | when it was made, when its agent started, or when it last changed or landed, as on a person's own board | How long |
| Pull requests | their addresses | The way to the work itself, for those whom the host lets in |
| What people said about it | the last 20 messages | See [below](#writing-to-a-person-about-a-task) |

Of the workspace its name goes along and the addresses of its repositories, which the server uses and
does not show, and nothing of its folders. Prompts, results,
output, branches, costs and the reasons of failures stay. The
[data boundary](../data-boundary-enforcement.md) holds.

**What is on the board**: tasks that are not archived, no routines, and of the finished ones
those with a landing in the last seven days, whether archived since or not. 300 for each
workspace at most, what is at work first.

**A shared workspace stays open** on the edge, as one with a switch on does. What others see
is looked at again each minute, because some of it changes without a change of a task, such
as the end of a test. A workspace that closed in between would open and close all day.

## How it goes over the connection

There is one outbound connection from an edge to its server
([coordination plane](../latere-integration/coordination-plane.md)). A new frame goes over it:

```go
// SharedWork is what a computer shows of one workspace. Each replaces the one before.
type SharedWork struct {
	Type      string       `json:"type"` // always FrameWork
	Workspace string       `json:"workspace"` // its ID, the same for as long as it exists
	Name      string       `json:"name"`
	Shown     bool         `json:"shown"` // false takes it off the board
	// Repositories are all of them, or none when a folder has no address at a host.
	Repositories []string     `json:"repositories"`
	Tasks        []SharedTask `json:"tasks"`
}
```

- The edge sends one for each shared workspace after each connect, and again when something
  in it that is shown has changed, once a second at most.
- An older server ignores the frame, as each peer does with one that it does not know.
- The server takes it only on a connection that joined with a token of its own. People with
  a token of latere.ai have no organization here.
- A frame is read up to 1 MiB. Titles are cut at 200 letters, more than 300 tasks are left
  out, a status that is unknown and an address that is not `https://` are dropped. What an
  edge sends is shown to others, so it is checked where it arrives.

The page asks `GET /api/o/{org}/board`, an event stream, over the one connection that a
page has for all of its streams (`internal/live`). It begins with every workspace that
is there, then has the members with whether a computer of theirs is connected, which also
says that this was all, and goes on with each that changes or goes away. A member who is
removed is cut off: whether they still belong is asked again every 15 seconds.

One server process is assumed, as elsewhere in it. With two, each would show the computers
that are connected to it.

## Writing to a person about a task

Step 2. A card opens, shows what was said about the task, and has a field to write to its
person. The server passes a message on to the computer that shows the task, which puts it on
the task. From there it comes back to the page as a part of what is shown.

**What people say about a task is a part of the task.** It is on the computer of its owner
(`Task.Remarks`) and nowhere else, and all members of the organization see it, as they see
the title. This way the server still keeps nothing, the page needs no second way to follow a
conversation, and who comes later sees what was said before. The last 50 messages of a task
are kept, and others see the last 20 of them.

**The agent does not get it by itself.** It acts on the owner's computer with the owner's
rights, so a message that reached it directly would let every member run commands there.
The owner reads it and passes it on: one press puts it into the field for the next message
to the agent, with the name of who wrote it, and the owner sends it. Members trust each
other with the work of the organization, not with each other's computers.

**The owner hears of it** as of work that waits for them: a line on the card, *Waiting for you* of
the day, and the notice, when those are on. It counts as read once the open task has shown
it. It does not make the task wait, and does not change since when it stands as it does.

**The owner answers** in the open task, or on the page of the organization, as from a phone.
Their computer has to be connected for that, too.

**The one who wrote is told whether it arrived.** The computer answers each message by its
ID. Without an answer in ten seconds, or when the connection ends before, the page says that
it may not have arrived, and the text stays in the field.

Two frames are new: `remark` goes to the computer, and `remark-taken` comes back. The server
writes the ID and the name of the member into the first, so nobody can write in the name of
somebody else. What a card shows of the conversation comes from the owner's computer,
though: an owner who changes the program can show words that nobody wrote.

## Assumptions

- Up to about 50 members, 100 workspaces and some thousand tasks at a time in an
  organization: about one megabyte in the memory of the server.
- Members who can read the same code may know from each other what they work on, once they show it.

## Constraints

- Without a server, or without a network, an edge has every function that it has now.
- The page works on a phone.

## Steps

1. **Looking**: the switch, the frame, the board. Built on 2026-12-26 in
   `internal/coordinator/work.go`, `internal/server/board.go`,
   `internal/handler/shared_work.go`, `internal/edge/team.go` and
   `frontend/src/server/ShownBoard.vue`.
2. **Writing** to the person about a task. Built on 2026-12-26 in
   `internal/store/remarks.go`, `internal/server/seat.go`, `internal/handler/remarks.go`,
   `internal/edge/team.go`, `frontend/src/server/ShownTaskDialog.vue` and
   `frontend/src/task/open/TaskRemarks.vue`.

## Tests

- What crosses the connection has the fields above and no others: a task with something
  in each of its fields is shared, and the frame is searched for all that must not be there.
- Off, nothing is sent; switched off, the workspace leaves the page of others at once.
- A member who cannot read one of the repositories of a workspace neither sees it nor can write about its
  tasks, and is told nothing of it.
- Two organizations at one server do not see each other, and neither does somebody who
  was removed, at most 15 seconds later.
- A computer that disconnects takes its part with it, and one that comes back brings it.
- A frame with an address that is a script, or a status nobody knows, does no harm.
- A message arrives at the task and at no agent. One about a task that is not shown, or of
  another organization, arrives nowhere.
- A computer that does not answer, or goes away meanwhile, is said to the one who writes.

## What this changes in earlier decisions

[Coordination Metadata Projection](../latere-integration/coordination-plane/metadata-projection.md)
has the server keep a copy of tasks, their usage and the tree of specs, for the figures of an
organization over time. This spec needs none of it. Figures over time stay with that one.
