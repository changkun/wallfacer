import { beforeEach, expect, it } from 'vitest';
import { aWorkspace, openWorkspace, stores } from '../../tests/page';
import { underRules } from '../../tests/rules';
import { aTask } from '../../tests/task';
import type { Task } from '../api/types';
import type { PullRef, ShippingLand } from '../api/types.gen';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWay } from './way';

const [APP, WEB] = ['/srv/app', '/srv/web'];
/** The workspace ships its work this way, apart from what is said for a folder. */
function ships(land: ShippingLand, of: Record<string, ShippingLand> = {}) {
  const chosen = (way: ShippingLand) => ({ land: way, check: '', release: 'none' as const, command: '' });
  const { workspace } = aWorkspace('one', [APP, WEB]);
  openWorkspace('one', [APP, WEB], { workspace: { ...workspace, shipping: chosen(land), shipping_of: Object.fromEntries(Object.entries(of).map(([folder, way]) => [folder, chosen(way)])) } });
}
const way = (over: Partial<Task> = {}, folders = [APP]) => useWay()(aTask({ status: 'waiting', worktree_paths: Object.fromEntries(folders.map((f) => [f, '/tmp/copy'])), ...over }));
const aPull = (over: Partial<PullRef> = {}): Partial<Task> => ({ pulls: { [APP]: { id: 'P7', number: 7, url: '', ...over } } });

beforeEach(() => { stores(); });

it('is what the workspace has chosen for the folders of the task', () => {
  ships('push', { [WEB]: 'pull_auto' });
  expect([way(), way({}, [WEB]), way({}, [APP, WEB]), way({}, [])]).toEqual(['merge', 'pull', 'merge', 'merge']);
  ships('pull');
  expect([way(), way({}, [])]).toEqual(['pull', 'pull']);
});

it('is a merge on this computer where the repository has no remote', () => {
  ships('pull');
  useOpenWorkspaceStore().state!.local = [APP];
  expect([way(), way({}, [WEB]), way({}, [APP, WEB])]).toEqual(['merge', 'pull', 'merge']);
});

it('is what a rule asks for in place of that', () => {
  ships('here');
  underRules({ land: 'pull' }, { lands: { [APP]: 'pull' } });
  expect([way(), way({}, [WEB])]).toEqual(['pull', 'merge']);
});

it('goes into the pull request that is open, and into another one when that has ended', () => {
  ships('pull');
  expect([way(aPull()), way(aPull({ closed: true })), way(aPull({ merged: 'c1' })), way(aPull(), [APP, WEB])]).toEqual(['update', 'pull', 'pull', 'pull']);
  ships('here');
  // Only one that a person wanted for this task counts more than the workspace.
  expect([way(aPull()), way(aPull({ wanted: true })), way({ landing: { accepted_at: '', in_pull: [APP] } })]).toEqual(['merge', 'update', 'pull']);
});
