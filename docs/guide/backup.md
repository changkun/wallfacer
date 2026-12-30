# Backup

Wallfacer keeps your tasks, notes and chats on your computer and nowhere else. A backup is one file with all of it. Put it on another disk, or into a folder that a service synchronizes, and you can go on when the computer is lost, or on another one.

## Make one

Open **Settings › This computer** and choose a folder under **Backup**. Then press **Back up**. Wallfacer does not have to be stopped, and tasks can go on.

Or run this in a terminal:

```
wallfacer backup
```

It writes the file into the folder in which you are and says where it is. `wallfacer backup /Volumes/Safe` writes it into another folder, and a path that ends with a file name gives it that name. A file that is there already is never replaced.

## One each day

Switch **Daily** on. Wallfacer then makes a backup once a day while it runs. On a computer that was off, it does so soon after the next start. The last seven daily ones stay, and older ones are deleted. Those that you make yourself are never deleted.

When a daily backup fails, for example because its disk is not connected, you get a notification, and **Settings › This computer** says why. Wallfacer tries again every hour.

Two computers can use the same folder. The name of the computer is in the name of the file.

## What is in it

| In a backup | Not in it |
|---|---|
| Tasks with what their agents wrote and did, and what they cost | Your repositories. Push them to a remote |
| Notes with their sound, chats, drawings, [pages](files.md#pages), and the [specs in the app](plan.md#where-specs-are) | The changes of tasks that are not merged. They are in the working copies |
| Your own events and routines, reminders, and what is planned for events | Events of connected calendars. They are read again |
| Workspaces, agents, workflows and [instructions](configuration.md#instructions) | Keys, tokens and sign-ins, and the [other devices](other-devices.md) that are connected |
| Settings | The [rules](rules.md) of your organization, which come from the server, and what you have spent under them |

A backup can be read by everybody who gets the file, also the notes in it. Choose the folder with that in mind.

To take keys and sign-ins along too, for example to a new computer, use the command:

```
wallfacer backup --with-secrets
```

Keep that file like a password, and delete it when you need it no more. Backups of the settings page never have them.

## Put one back

1. Stop Wallfacer. The command refuses while it runs.
2. Run the command that **Restore** in **Settings › This computer** shows for your last one, or `wallfacer restore <file>` for another.
3. Start Wallfacer again.

Nothing is deleted. What was there before is moved into a folder of its own, `before-restore-` and the time, in `~/.wallfacer`, and the command prints its path. Delete it when everything is as you want it. To go back, stop Wallfacer again and move what is in that folder to where it was.

The keys, the sign-ins and the working copies of this computer stay as they are.

The command checks the file before it changes anything. It refuses one that is damaged, that is no backup, or that was made by a newer version of Wallfacer. Update Wallfacer in that case.

### On another computer

Install Wallfacer and restore the file before you start it.

- Your repositories have to be at the same paths as before. For those that are not, choose the folders of the workspace again.
- Enter your keys in the settings and sign in again, unless the backup was made with `--with-secrets`.
- An agent that you write to about an old task starts anew. The program that ran it keeps its memory itself, on the old computer.

## Limits

- Backups are not encrypted. Keep them on an encrypted disk where that matters.
- With `WALLFACER_HOME`, `DATA_DIR` or `ENV_FILE`, or the flags for them, your things are in other places. The command in the settings names them; for one that you type yourself, set the same as for `wallfacer run`.
- Agents and workflows are not in it when `WALLFACER_AGENTS_DIR` or `WALLFACER_FLOWS_DIR` names another folder for them.
- `wallfacer web`, the server for several people, has a [backup of its own](configuration.md#backup-of-a-server).

## See also

- [Configuration](configuration.md#files-and-locations): all files of Wallfacer and what they are for.
- [Workspaces](workspaces.md): folders, branches and working copies.
