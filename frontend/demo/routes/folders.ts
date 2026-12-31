// The folder of the project: the app that runs from it or from a working copy, the comments on
// its files, and its branch, which has a remote with two commits that are not here yet.
import type { CommentThread, FolderGit } from '../../src/api/types.gen';
import { previewOf } from '../exampleApp';
import { FOLDER, type World, newID, now } from '../world';
import type { Table } from './table';
import { newTask } from './tasks';

const START_MS = 1500;
const SYNC_MS = 1800;
/** The commits that a sync gets. */
const BEHIND = 2;

const later = (ms: number) => new Promise((done) => { setTimeout(done, ms); });

function show(world: World, of: string, phase?: 'starting' | 'running') {
  world.previews = [...world.previews.filter((p) => p.of !== of), ...(phase ? [previewOf(of, phase)] : [])];
  world.channels.tell('/tasks/stream', 'previews', world.previews);
}

function branchIs(world: World, change: Partial<FolderGit>) {
  world.branch = { ...world.branch, ...change };
  world.channels.tell('/git/stream', 'message', [world.branch]);
}

export const folders: Table = {
  'POST /previews/{of}': ({ world }, { at: { of } }) => {
    show(world, of, 'starting');
    setTimeout(() => { show(world, of, 'running'); }, START_MS);
    return { status: 'starting' };
  },
  'DELETE /previews/{of}': ({ world }, { at: { of } }) => { show(world, of); return { status: 'ok' }; },

  'GET /git/status': ({ world }) => [world.branch],
  'POST /git/sync': async ({ world }) => {
    branchIs(world, { syncing: true });
    await later(SYNC_MS);
    branchIs(world, { syncing: false, ahead_count: 0, behind_count: 0 });
    return { got: BEHIND };
  },

  'GET /comments': ({ world }) => world.comments,
  'POST /comments': ({ world }, { body: { folder, path, removed = false, from, to, lines, text } }) => {
    world.comments.threads.push({ id: newID(), folder: folder || FOLDER, path, removed, from, to, lines, state: 'open', sent: 0, said: [{ id: newID(), text, at: now() }] });
    world.channels.tell('/comments/stream', 'comments', {});
    return world.comments;
  },
  // Those on specs go to a chat, and those on code to a new task.
  'POST /comments/send': ({ world, board, talk }, { body }) => {
    const given = world.comments.threads.filter((thread) => body.threads?.includes(thread.id));
    const isOnSpec = (thread: CommentThread) => thread.path.startsWith('specs/');
    const give = (threads: CommentThread[], to: (text: string, name: string) => CommentThread['receiver']) => {
      if (!threads.length) return;
      const text = threads.map((thread) => `${thread.path}:${thread.from}\n${thread.said.at(-1)?.text}`).join('\n\n');
      const receiver = to(text, `Comments on ${threads[0].path.split('/').at(-1)}`);
      for (const thread of threads) Object.assign(thread, { state: 'given', sent: thread.said.length, receiver });
    };
    give(given.filter(isOnSpec), (text, name) => {
      const { id } = talk.begin(undefined, name, undefined);
      talk.send(id, text, { focused_spec: given.find(isOnSpec)?.path });
      return { kind: 'chat', id, name };
    });
    give(given.filter((thread) => !isOnSpec(thread)), (text, name) => {
      const task = newTask({ title: name, prompt: text });
      world.add(task);
      board.start(task.id);
      return { kind: 'task', id: task.id, name };
    });
    world.channels.tell('/comments/stream', 'comments', {});
    return world.comments;
  },
};
