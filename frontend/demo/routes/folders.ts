// The folder of the project: the app that runs from it or from a working copy, the comments on
// its files, and its branch, which has a remote with two commits that are not here yet.
import type { FolderGit } from '../../src/api/types.gen';
import { previewOf } from '../exampleApp';
import { FOLDER, type World, newID, now } from '../world';
import type { Table } from './table';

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
};
