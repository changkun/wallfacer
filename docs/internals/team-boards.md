# Boards of a Team

A board of a team is on the [server](auth-and-identity.md#people-and-organizations), and the agents that work on its tasks are on the computers of its members. This page says how the server knows who may see a board, how a computer keeps in step with it, and what happens when a task changes hands. How it is used is in the [guide](../guide/team.md), and why it is built like this in the [spec](../../specs/cloud/local-edge-and-server/shared-board.md).

| Package | Does |
|---|---|
| `internal/teamboard` | what a server and a computer say to each other about a board, and the limits of it |
| `internal/teamboard/client` | asks the server, on behalf of a computer |
| `internal/teamboard/desk` | keeps the tasks, projects and notes of a workspace in step with a board |
| `internal/boardkey` | says what the keys in repositories are for, for boards and for comments, and how long one for comments is used. The [place](architecture.md#the-border-to-the-code) of the code makes and finds them (`Keys`) |
| `internal/server/boards` | keeps the boards, in PostgreSQL or in memory, and decides who may do what |

## Who may see a board

The server has no code and no credentials for a host. It lets a person see a board when a computer of theirs has shown the key of each of its repositories.

- A key is the ID of a commit without content, named by the ref `refs/wallfacer/access/<board>`. `git ls-remote` answers both questions at once: whether the person can read the repository, and what the key is. The ref is no branch, so no clone has it.
- The server keeps only hashes of the keys (`board_repositories`). Somebody who reads its database cannot use them.
- Every computer asks its hosts as described in [Access follows the repository](auth-and-identity.md#access-follows-the-repository), and shows what it found with `PUT /api/edge/boards/keys`. `Boards.Show` compares all of them. When all fit, there is a row in `board_readers` for this computer, which counts for 24 hours. When a host has refused one, the row is removed at once.
- A repository that did not answer is neither found nor refused. The row then stays until its time is over.
- The keys belong to one board. Somebody who claims a repository that they cannot read makes a board of their own and learns nothing of others.
- After a day, the server marks a board as `keys_due` for its owner, whose computer makes new keys at the next question. So whoever lost access at the host does not learn the next one.

A board that the person may not see is answered like one that does not exist. The check and what depends on it are one transaction (`Boards.onBoard`).

The comments on specs have [a key of their own](auth-and-identity.md#the-key-for-comments), because a repository can have comments and be on no board.

## Who may do what

`teamboard.Rights` is the one table: for each act, the parts that may do it, such as the lead of the project. `teamboard.May` answers from it on the server, on the computer and, since each view of a board has the table, in the console (`team/rights.ts`). To let somebody else do something is a change of this table and of nothing else. Whether an act is possible at the moment is no right, and is decided where it is done: a task that is over cannot be taken by anybody.

- The server is the only one that enforces it. The computer asks before it changes a project here, so that the person hears it at once.
- `View.HasGone` is about somebody who is no member any more, or whom the host refuses the code: there is no row of theirs in `board_readers`. A computer that has not proved its keys for a day has its row, so its person does not see the board and has not gone (`Person.Sees`, `Person.Gone`).
- Who has gone holds nothing. Their tasks can be taken by anybody, `LeadOf` answers with the owner of the board, and anybody can make themselves the owner of their board. Only then can they rename it or take it down.
- `board_projects.lead` is known only to the server. A computer sends projects without it, and `POST …/projects/{project}/lead` changes it.

## What the server keeps

The texts and titles, reporter and owner, order, tags, what a task waits for, messages, who did what, and what the computer of the owner has said last about how a task stands. It gets no output, no changes and no paths.

Beside the tasks it keeps the files that their texts name (`board_files`), the projects (`board_projects`) and the notes that somebody has shared (`board_notes`). The content of a file is in the database and not beside it, so that a backup has all of it and a second process needs no disk in common.

Each field has one writer, so there is nothing to merge: the server has the last word on text, order and owner, and the computer that carries a task on its state. `carried` is that computer. A person with two computers works on a task on one of them, and the other is told that it is `elsewhere`.

A board has a revision that grows with each change, and a task carries the one of its last change. Whoever asks names the revision that they know and gets what is newer. A task that was withdrawn is named as `gone` to whoever may still have it, however long ago they asked. One that is over leaves the board after seven days, and nobody is told then: its card says when, in `leaves`.

The routes are there twice, under `/api/o/{org}/boards` for a browser and under `/api/edge/boards` for a computer (`internal/server/teamboards.go`). Over the connection of the computer go only the frames `boards` and `board-keys`, which say that there is something to ask for, and not what. `board-keys` also comes for a new key for comments. Nothing is lost with a connection.

## How a computer keeps in step

A workspace names its board (`team_board` in `workspaces.json`), which is one of the [organization that it belongs to](auth-and-identity.md#the-organizations-of-a-computer). While it is open it has a `desk.Desk`, and `Board.followTeam` calls `Desk.Sync` after each change of its tasks, after each notice of the server, and once a minute.

**The tasks of others are not in the store.** The store has what this computer works on. The automation cannot start what is not there, and every other part of the program goes on without knowing of teams. The page gets the others by the event `team` of the stream of the workspace, and lays both together (`frontend/src/board/`). To the server, a request of the page goes through the computer (`Board.askTeam`), which has the token.

`Sync` compares and does not replay. It gives the same result however long there was no network, and may be broken off anywhere:

1. `sameProjects`: the projects of both sides, before the tasks that belong to them.
2. `sameNotes`: the notes that are shared.
3. `takeUp`: tasks that are the person's and that no computer carries. It first says that this one does, which one computer gets, and then makes the task here.
4. `goAlong`: tasks that are on both sides. The text of the server is taken over; one that was changed here goes there. When both have changed, that of the server counts, and mine is an event in the history of the task. Then messages, then how the task stands.
5. `publish`: tasks here that are not on the board, unless they are over, archived or routines.
6. `order`: the backlog here takes the order of the board.

A task knows its board by `Task.Shared` (`internal/store/shared.go`): the ID there, and the version and checksum of the text that both sides had last. A server that does not go along with one task is not asked about it again until there is news (`Desk.refused`), and the others go on.

What the person sees of it is the state of the desk: `asking`, `here`, `away`, `gone` or `left`. A board that the server does not name counts as `gone` only if it has seen the keys in the last two hours (`Desk.Prove`), and as `asking` otherwise: after a start, or when the computer was asleep for so long that the server has forgotten them.

A text that somebody else has changed is an instruction to an agent with the rights of the owner. `Shared.ChangedBy` names who changed it, and `isHeldByTeam` keeps the automation from starting the task until the owner has seen it.

### Files

A text names its files by ID, name, type and size. `giveFiles` has the server keep what it does not have before it is told of the text, and `takeFiles` fetches them before there is a task here that an agent can start on. An ID is random and its content never changes, so one that the server has is not sent again. The server takes a file only for a board that the person sees, removes it when no task names it any more (`tx.dropFiles`), and sweeps those for which no text ever came (`tx.sweepFiles`).

`Task.Shared.Files` has for each file whether the server took it. A text goes to the others also without a file for which there was no room (`board_files_full`), and that one is tried again with the next text. `Task.Shared.Absent` has those that the text names and the server does not have.

### Projects

Each side changes a project as a whole, and there is no single writer. `team-projects.json` in the data of the workspace has what both sides had last (`metOnDisk`), and `merging` compares three texts: a field that only one side changed is that of this side, and one that both changed is that of the server. The name, the goal and whether it is open are always those of the server when the person may not change them (`mayChange`), so a change that was made while the computer was away goes back. Specs are added and removed one by one. On the board, a spec is named by repository and path; one in a folder without a repository of the board stays here and is not sent.

### Notes

A note that is shared is an ordinary note in the [folder of notes](notes.md), with `shared` in its `note.json`: the board, its ID there, who shared it if that was not from this folder, and the version and checksum of what both sides had last. So everything that reads notes, such as the search and what agents are told, needs to know nothing of teams.

- A view of the board has only `notes_at`, the revision at which a note changed last. When that is new, `takeNotes` asks for the versions of all notes and then for each note that is another one. What is not among them is not shared any more.
- A save goes to the disk first. `Desk.NoteWritten` says that there is something to send, and the next `Sync` does that. The notes are also looked at with each question to the server, because people edit the files with other programs.
- `Folder.Take` replaces a text only if it is still the one that was compared. When it has something that the others do not, that becomes a note of its own first (`shared.kept`).
- `Folder.Release` removes a copy that says nothing new, and makes any other one a note of this folder. It is called for a note that is not on the board any more, for all of them when the person leaves the board, and for the copies when the state of the desk is `gone` or `left`.
- To record, to add a transcript, to have it written up and to delete it are refused for a copy (`note_shared_by_other`). Deleting a note of one's own asks the server first, so that it is gone for everybody or for nobody.

Opening a board makes a workspace of its own, because everything in a workspace that shows a board is published. Sharing turns the open workspace into the board, for the same reason.

## Handing over

`Desk.GiveBack` has the workspace ready the work first and tells the server afterwards, so that a push that fails changes nothing.

- `HandOver` of the workspace (`internal/core/team_board.go`) stops the agent. `Runner.HandOver` then commits what is in the working copies, without the hooks of the person, and pushes it. The branch is `task/<task>-<commit>`, which nobody has had before, so nothing is ever forced. With an open pull request it is the branch of that one.
- A rebase or merge that is half done is refused (`task_work_half_done`), a repository that the agent has made inside the copy as well (`task_work_nested`), and so is work that lands (`task_work_landed`).
- `Runner.TakeUp` on the other computer fetches the commit, makes working copies that begin there, and has the pull request go on. Then `DropBranch` removes the branch from the remote, unless it is that of a pull request or somebody has pushed to it since. Where the remote has lost the commit, the task begins anew, and its agent is told so.
- The task that was handed over goes to the trash on the first computer. When somebody took it away, it stays, with `Shared.Left`, for what is in its working copies.

## Tests

`internal/server/boards` runs its tests against memory and PostgreSQL. `internal/handler/team_board_test.go` has a real server and two computers in one process, with repositories that share a remote. `internal/server/servertest` is that server.
