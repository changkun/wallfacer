# Boards of a Team

A board of a team is on the [server](auth-and-identity.md#people-and-organizations), and the agents that work on its tasks are on the computers of its members. This page says how the server knows who may see a board, how a computer keeps in step with it, and what happens when a task changes hands. How it is used is in the [guide](../guide/team.md), and why it is built like this in the [spec](../../specs/cloud/local-edge-and-server/shared-board.md).

| Package | Does |
|---|---|
| `internal/teamboard` | what a server and a computer say to each other about a board, and the limits of it |
| `internal/teamboard/client` | asks the server, on behalf of a computer |
| `internal/teamboard/desk` | keeps the tasks of a workspace in step with a board |
| `internal/boardkey` | puts keys into repositories and finds them, for boards and for comments |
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

## What the server keeps

The texts and titles, reporter and owner, order, tags, what a task waits for, messages, who did what, and what the computer of the owner has said last about how a task stands. It gets no output, no changes and no paths.

Each field has one writer, so there is nothing to merge: the server has the last word on text, order and owner, and the computer that carries a task on its state. `carried` is that computer. A person with two computers works on a task on one of them, and the other is told that it is `elsewhere`.

A board has a revision that grows with each change, and a task carries the one of its last change. Whoever asks names the revision that they know and gets what is newer. A task that was withdrawn is named as `gone` to whoever may still have it, however long ago they asked. One that is over leaves the board after seven days, and nobody is told then: its card says when, in `leaves`.

The routes are there twice, under `/api/o/{org}/boards` for a browser and under `/api/edge/boards` for a computer (`internal/server/teamboards.go`). Over the connection of the computer go only the frames `boards` and `board-keys`, which say that there is something to ask for, and not what. `board-keys` also comes for a new key for comments. Nothing is lost with a connection.

## How a computer keeps in step

A workspace names its board (`team_board` in `workspaces.json`, with the ID of the organization). While it is open it has a `desk.Desk`, and `Board.followTeam` calls `Desk.Sync` after each change of its tasks, after each notice of the server, and once a minute.

**The tasks of others are not in the store.** The store has what this computer works on. The automation cannot start what is not there, and every other part of the program goes on without knowing of teams. The page gets the others by the event `team` of the stream of the workspace, and lays both together (`frontend/src/board/`). To the server, a request of the page goes through the computer (`Board.passToTeam`), which has the token.

`Sync` compares and does not replay. It gives the same result however long there was no network, and may be broken off anywhere:

1. `takeUp`: tasks that are the person's and that no computer carries. It first says that this one does, which one computer gets, and then makes the task here.
2. `goAlong`: tasks that are on both sides. The text of the server is taken over; one that was changed here goes there. When both have changed, that of the server counts, and mine is an event in the history of the task. Then messages, then how the task stands.
3. `publish`: tasks here that are not on the board, unless they are over, archived or routines.
4. `order`: the backlog here takes the order of the board.

A task knows its board by `Task.Shared` (`internal/store/shared.go`): the ID there, and the version and checksum of the text that both sides had last. A server that does not go along with one task is not asked about it again until there is news (`Desk.refused`), and the others go on.

What the person sees of it is the state of the desk: `asking`, `here`, `away`, `gone` or `left`. Until the server has seen the keys since the start, a board that it does not name counts as `asking` and not as `gone`.

A text that somebody else has changed is an instruction to an agent with the rights of the owner. `Shared.ChangedBy` names who changed it, and `isHeldByTeam` keeps the automation from starting the task until the owner has seen it.

Opening a board makes a workspace of its own, because everything in a workspace that shows a board is published. Sharing turns the open workspace into the board, for the same reason.

## Handing over

`Desk.GiveBack` has the workspace ready the work first and tells the server afterwards, so that a push that fails changes nothing.

- `HandOver` of the workspace (`internal/handler/team_board.go`) stops the agent. `Runner.HandOver` then commits what is in the worktrees, without the hooks of the person, and pushes it. The branch is `task/<task>-<commit>`, which nobody has had before, so nothing is ever forced. With an open pull request it is the branch of that one.
- A rebase or merge that is half done is refused (`task_work_half_done`), and so is work that lands (`task_work_landed`).
- `Runner.TakeUp` on the other computer fetches the commit, makes worktrees that begin there, and has the pull request go on. Then `DropBranch` removes the branch from the remote, unless it is that of a pull request or somebody has pushed to it since. Where the remote has lost the commit, the task begins anew, and its agent is told so.
- The task that was handed over goes to the trash on the first computer. When somebody took it away, it stays, with `Shared.Left`, for what is in its working copies.

## Tests

`internal/server/boards` runs its tests against memory and PostgreSQL. `internal/handler/team_board_test.go` has a real server and two computers in one process, with repositories that share a remote. `internal/server/servertest` is that server.
