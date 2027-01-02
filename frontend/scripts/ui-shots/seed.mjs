// Writes the demo data: a day of work on a small project.
//
//   node seed.mjs --data <folder> --home <folder> --ws <folder>
//
// --data is the server's data folder, --home the home folder to start it with
// (HOME=<folder> wallfacer run -data <folder>), and --ws becomes the workspace,
// a git repository. All three are emptied first. What is written is in seed/:
//
//   workspace.mjs   the program, its history and the unfinished work
//   tasks.mjs       the tasks as stories, which write-task.mjs makes files of
//   chats.mjs       the chats
//   agents.mjs      agents and workflows of one's own
//   notes.mjs       the notes and their transcripts
//   whiteboard.mjs  the drawings
//   pages           what agents made for a person to look at
//   clock.mjs       when it all happened: up to now
import { chmodSync, cpSync, mkdirSync, realpathSync, rmSync, writeFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { writeChats } from './seed/chats.mjs';
import { writeAgents } from './seed/agents.mjs';
import { stories } from './seed/tasks.mjs';
import { writeNotes } from './seed/notes.mjs';
import { writeSchedule } from './seed/schedule.mjs';
import { writeDrawings } from './seed/whiteboard.mjs';
import { writeTask } from './seed/write-task.mjs';
import { writeWorkingCopies, writeWorkspace } from './seed/workspace.mjs';

function folder(name) {
  const i = process.argv.indexOf(`--${name}`);
  if (i === -1 || !process.argv[i + 1]) throw new Error(`--${name} is missing`);
  const path = resolve(process.argv[i + 1]);
  rmSync(path, { recursive: true, force: true });
  mkdirSync(path, { recursive: true });
  return realpathSync(path); // the server knows a folder by its real path
}
const [data, home, workspace] = ['data', 'home', 'ws'].map(folder);

// The name of a workspace's data: what keyOfFolders in internal/migrate gives an older
// workspace with this one folder.
const key = createHash('sha256').update(workspace).digest('hex').slice(0, 16);
const store = join(data, key);
const config = join(home, '.latere');
const worktrees = join(config, 'worktrees');
mkdirSync(store, { recursive: true });
mkdirSync(worktrees, { recursive: true });

const commits = writeWorkspace(workspace);
const copies = writeWorkingCopies(workspace, commits, worktrees);
const tasks = stories(commits).map((story) => writeTask(story, { store, workspace, copies: worktrees, commit: story.commit, copy: copies[story.id] }));
writeNotes(store, workspace);
writeDrawings(join(store, 'whiteboards'));
cpSync(join(dirname(fileURLToPath(import.meta.url)), 'seed', 'pages'), join(store, 'pages'), { recursive: true });

const chats = join(config, 'agent-sessions', key);
mkdirSync(chats, { recursive: true });
writeChats(chats, workspace);
writeAgents(config);
writeSchedule(config, key);

// The agents of the demo are a stand-in, so that nothing calls a model.
const agent = join(home, 'agent');
writeFileSync(agent, `#!/bin/sh\nexec '${process.execPath}' '${join(dirname(fileURLToPath(import.meta.url)), 'agent.mjs')}' "$@"\n`);
chmodSync(agent, 0o755);
writeFileSync(join(config, 'workspace-groups.json'), JSON.stringify([{ name: 'Latere', workspaces: [workspace] }], null, 2));
writeFileSync(join(config, '.env'), `ANTHROPIC_API_KEY=sk-demo-placeholder\nOPENAI_API_KEY=sk-demo-placeholder\nWALLFACER_HOST_CLAUDE_BINARY=${agent}\nWALLFACER_HOST_CODEX_BINARY=${agent}\n`);

// What the person was told lately, which the Inbox lists.
const told = [
  { title: 'The daily backup failed', text: 'Backup folder not found. Connect its disk, or choose another folder', path: '/settings?tab=backup', minutes: 26 * 60 },
  { title: 'Team meeting', text: 'In 10 minutes · Room 2', path: '/schedule', minutes: 3 * 60 },
  { title: 'Look at the release together', text: 'Brief failed. See the server log.', path: '/schedule', minutes: 48 },
];
writeFileSync(join(config, 'notices.json'), JSON.stringify({ notices: told.map(({ minutes, ...n }, i) => ({ id: `told-${i}`, ...n, at: new Date(Date.now() - minutes * 60_000).toISOString() })) }));

console.log(JSON.stringify({ data, home, workspace, group: key, tasks: tasks.length }, null, 2));
