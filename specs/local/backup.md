---
title: "Backup and Restore"
status: complete
depends_on: []
affects:
  - internal/backup/
  - internal/pkg/folderlock/
  - internal/envconfig/
  - internal/cli/
  - internal/edge/
  - internal/apicontract/routes.go
  - frontend/src/settings/
  - docs/guide/backup.md
effort: medium
created: 2026-12-26
updated: 2026-12-26
author: changkun
dispatched_task_id: null
---

# Backup and Restore

Everything that Wallfacer knows is in one folder of the person's computer. The
documentation says that a copy of it is a backup, and leaves the rest to the person: to
think of it, to stop the server first, to know that the folder also holds their keys and
some gigabytes of working copies, and to find out how to put it back.

`wallfacer backup` writes one file, `wallfacer restore` puts it back, and the settings can
make one a day.

## What it stands on

| Assumption | If it does not hold |
|---|---|
| A file of the folder is replaced as a whole, or only grows | A file could be half in the backup. Sound that is being recorded is the one file that is written in place; its record says how much of it counts |
| One server uses a folder, and runs while a backup is made | Several may, as before. A restore needs all of them to be stopped |
| Tasks and notes are in the folder | `DATA_DIR` and `ENV_FILE` can place them elsewhere. Both commands know the flags of `wallfacer run` for it |

Constraints:

- **A backup goes to places that others can read**: a disk of the company, a folder that a
  service synchronizes. So it holds no secret unless the person asks for it.
- **A backup is complete or absent.** One that is not is found when it is needed.
- **A restore can be a mistake.** So it deletes nothing.

## What is in it

Everything in the folder but what is named here. A list of what is left out fails to the
safe side: a file that a later version adds is saved without anybody thinking of it.

| Left out | Why |
|---|---|
| `worktrees/`, `tmp/` | Working copies and scratch space |
| `calendars/read-*.json` | Read again from the calendars |
| `instance-id` | Names this computer. Two must not have the same |
| `server.lock`, `data/running`, `processes`, `before-restore-*`, files that are being written | Belong to this folder alone |
| Secrets: `*.secret`, `server-api-key`, `cookie-key`, `server.json`, all of `.env` but the settings that Wallfacer knows and that are none | They open accounts. A line of `.env` that Wallfacer does not know can be one too |

`--with-secrets` adds the last row, also what is in the keyring of the system. The daily
backup never does.

Not in the folder, and so not in a backup:

- **the repositories**, and **changes of tasks that have not landed**: they are in working
  copies and in the branches of the repositories. The command, the settings and the guide
  say so, because this is what a person expects to be there;
- the sessions of the agent programs, such as `~/.claude`. A task that goes on after a
  restore on another computer starts a new session.

## The file

A zip, since every system opens one, a file of it can be taken out by hand, and its list
of contents comes last: a file that was cut off is not a zip. In it, the files are where
they are in `~/.wallfacer`, whatever the folders are called on the computer. The first
file, `wallfacer-backup.json`, has the number of the format, the time, the version of
Wallfacer and whether secrets are in it. The number changes when an older version could
not restore the file correctly. A version that meets a higher one refuses it.

It is written beside its place under another name, only readable for its person, and
renamed when it is on the disk. It never replaces a file. A place inside the folder is
refused, since each backup would hold the ones before.

**While the server runs.** The folder is read file by file, so two files can be from
moments that lie seconds apart, as after a crash. The server is made for that. Events of a
task can be packed into one file while a backup is made, and their files go away. So a
folder in which a file was gone is read again until none is.

## Restore

`wallfacer restore <file>` replaces what a backup holds, and only that:

1. It reads the list of contents. It refuses a file that is no backup, one of a newer
   version, and one with a name that leads out of the folder, twice the same name, or
   anything but files.
2. It takes the lock of the folder. Every server holds it, shared with others, from its
   start to its end, and the system lets go of it when a process dies. When a server has
   it, the restore refuses.
3. It unpacks into a folder inside the folder. A fault, such as a full disk, or a file
   whose checksum is wrong, ends it here with nothing changed.
4. It moves what is there into `before-restore-<time>/` in the same folder and what was
   unpacked into its place. If a move fails, those before it are undone.
5. It prints where the state from before is.

What a backup leaves out stays where it is: the working copies, the sign-ins and the keys.
So a restore on the same computer neither loses the work of a task nor signs anybody out.
The settings of the backup are put into the present `.env` beside its keys.

The first idea was to move the whole folder aside. Its working copies would have lost
their place, which git remembers, and it would have to sign in everywhere again.

## In the settings

A tab **Backup** with one folder for both ways:

- **Back up now** writes a file into the folder. A download was the alternative. It needs
  no folder, but it is a second way that says nothing about when the last one was made.
- **Every day** is off at first. A backup is made when the server runs and there is none of
  that day yet, so also on a computer that sleeps at night. The seven latest daily ones
  are kept. Older ones are deleted, but only files whose names say that they are daily
  ones of this computer. Those of the button and of the command stay.
- **The last one**: when, how large, where. When the latest try has failed, why. A daily
  backup that fails is tried again after an hour, and the person is told once a day, like
  of work that needs them, but without a switch: they have asked for the backups.

Names are `wallfacer-<computer>-<date>-<time>.zip`, with `daily-` before the date for daily
ones. The name of the computer keeps two computers with the same synchronized folder
apart.

Restoring is not in the settings. It needs the server to be stopped, and it is needed when
there is no server. The tab says the command.

## Limits

- Not for a server for several people (`wallfacer web`). It keeps its data in PostgreSQL and has a
  [backup of its own](../cloud/local-edge-and-server/running-a-server.md#backup).
- No encryption. Who needs it keeps the file on an encrypted disk.
- Folders named by `WALLFACER_AGENTS_DIR` and `WALLFACER_FLOWS_DIR` are not in it.

## Tests

- A folder with all kinds of files is saved and restored elsewhere, and is the same but
  for what is left out. No secret is anywhere in the file; with the flag all are, also
  those of the keyring.
- Tasks are written and packed while backups are made, and each backup has every event up
  to some moment.
- Each refusal of a restore, and a restore that fails in between, leave the folder as it
  was. A running server is refused as the real program.
- Days pass: one backup each day, seven stay, files of others stay, a failure is told once
  a day and tried again.
- The console: choosing, switching on, backing up, a failure.
