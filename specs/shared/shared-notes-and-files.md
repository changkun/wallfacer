---
title: "Notes and Files in a Shared Workspace"
status: complete
depends_on:
  - specs/shared/organizations-and-projects.md
  - specs/cloud/local-edge-and-server/shared-board.md
affects:
  - internal/teamboard/
  - internal/server/
  - internal/notes/
  - internal/attachment/
  - internal/handler/
  - frontend/src/notes/
  - frontend/src/team/
  - docs/guide/
effort: large
created: 2026-12-27
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Notes and Files in a Shared Workspace
A team that shares a board sees the text of its tasks. The pictures in that text, the notes behind it and the projects
that it is divided into stay on the computer of whoever made them. After this, they are where the task is.

## Problem

- **A task says "as in the picture", and the others have no picture.** Whoever takes the task gives their agent a text
  that names a file which is not there.
- **What was agreed in a meeting reaches one computer.** The agents of the others do not know it, and do something
  else.
- **A project is there for one person.** To the others, all of its tasks are in "General", and their agents do not
  know its goal.

## Files of a task

**They go with the text, without a question.** The text is shared already and speaks of them.

- A computer gives the files of a task to the server before the text that names them. The computer that takes the task
  fetches them into the folder of the task, so that the agent gets them as if the person had put them there.
- A page can add files to a task that nobody has yet, and shows those of a task that is on no computer of the person.
- A file has the ID that it got when it was chosen, on each computer and on the server. Its content never changes, so
  an ID that the server has needs no second transfer. A hash would find equal files, which are rare.
- **Limits:** 25 MB for a file and 20 files for a text, as on one computer, and 1 GB for a board. A file for which
  there is no room is named beside the task and not shared. The task arrives all the same.
- A file is gone from the server when no task on the board names it. A task that is over leaves the board after seven
  days, and its files with it. When it goes on after that, its computer sends them again.
- Messages between people have no files today, and what was said to an agent is not shared.

## Notes

**A note is shared when its author says so.** It is often about a talk with people who do not know Wallfacer, and it
can be about a person of the team. So sharing a board does not share the notes.

| Of a note | Shared |
|---|---|
| Title, text, time, project, people | Yes |
| Recording and transcript | **No.** They stay on the computer that has them |
| What Wallfacer proposes from it | No. The tasks that come from it are on the board |
| The event in the calendar, and the brief for it | No |

- The computer of each member has the shared notes in the folder of notes, so that they are found, listed and told to
  agents as their own are.
- Everybody with access reads and changes a shared note. It is saved on the computer first and goes to the server
  after that, so writing needs no connection. A change names the version that it began with. When somebody else was
  first, their text counts, and mine becomes a note of my own beside it: two texts cannot be merged without reading
  them.
- To record, to add a transcript and to write a note up is for whoever shared it. A copy has nothing that would be
  lost with it.
- Whoever shared a note can take it back, and so can the owner of the board. It is gone from the server and from the
  computers of the others then, and stays with its author.
- Somebody who does not see the board any more has the notes of others no longer. A change that did not reach the
  server stays, as a note of their own.
- The notes are read in Wallfacer on a computer. The page of the server shows the board alone.

## Projects

- The server has the ID, the name, the goal and the specs of each project, and whether it is closed. A spec is named
  by its repository and its path. A task and a note name their project.
- Everybody with access changes them, as on one computer.
- When two people change a project at once, each field is that of whoever changed it, and the specs that one adds are
  added to those of the other. For that, each computer keeps what both sides had last.
- A project is closed only when it has no open task on the board, also none of somebody else.
- Two projects can get the same name at the same moment on two computers. Both stay, and a person renames one.

## On the server

| Table | Has |
|---|---|
| `board_files` | board, ID, size, type, since when, content |
| `board_notes` | board, ID, title, text, time, people, project, who shared it, who changed it, version |
| `board_projects` | board, ID, name, goal, specs, when it was made and closed, version |
| `board_tasks` | in addition the project and the files, each with ID, name, size and type |
| `boards` | in addition the revision at which a note changed last |

The content of a file is in the database and not beside it. The server has one place for its state, so a backup has
all of it, and a second process needs no shared disk. Access is that of the board: everybody who can read its
repositories.

A view of the board has all projects, because there are few. Of the notes, it names only the revision at which one
changed last. When that is a new one, the computer asks for the versions of all notes, and then for each note of which
it has another version. What is not among them is gone.

## Steps

1. Files of a task.
2. Projects.
3. Notes.

## Tests

- A picture in a task that a member writes is in the prompt of the agent of another member who takes it.
- A file for which there is no room is named and not sent, and the task arrives.
- A file that no task names any more is gone from the server.
- A project that a member makes is there for the others, with its goal, and the task that they take is in it.
- Two people change a project at once: one its name, the other its goal. Both have both.
- A note that nobody shared never leaves the computer.
- A shared note is listed for the agents of another member, in its project. The transcript is not.
- Two people change a note at once: the text of the second is there as a note of their own.
- Somebody who loses access to the repository gets neither notes nor files, and the notes of others on their computer
  are gone.
- A backup of the server that is restored has the files.
