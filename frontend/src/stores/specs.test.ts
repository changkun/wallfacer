import { beforeEach, describe, expect, it } from 'vitest';
import type { SpecNode, SpecTree } from '../api/types';
import { Refusal, serve, settle, stores } from '../../tests/page';
import { useToastStore } from '../ui/toast';
import { useConfigStore } from './config';
import { useSpecStore } from './specs';

const node = (workspace: string, path: string, title: string): SpecNode => ({
  workspace, path, children: null, is_leaf: true, depth: 0, dispatchable: false, blocked_by: null,
  spec: { title, status: 'drafted', depends_on: null, affects: null, effort: 'small', created: '', updated: '', author: '', dispatched_task_id: null, path, track: 'local', doc: false },
});
/** The answer of the server for these folders. */
const answer = (...folders: { workspace: string; nodes: SpecNode[]; roadmap?: boolean }[]): SpecTree => ({
  nodes: folders.flatMap((f) => f.nodes), progress: null,
  groups: folders.map(({ workspace, nodes, roadmap }) => ({
    workspace, label: workspace.slice(1), nodes, progress: null,
    index: roadmap ? { path: 'specs/README.md', workspace, title: 'Roadmap', modified: '' } : undefined,
  })),
});

let specs: ReturnType<typeof useSpecStore>;
beforeEach(() => {
  stores();
  specs = useSpecStore();
});

describe('the specs of a workspace with two folders', () => {
  const same = 'specs/local/foo.md';
  beforeEach(() => specs.applyTree(answer(
    { workspace: '/a', nodes: [node('/a', same, 'Foo of a')], roadmap: true },
    { workspace: '/b', nodes: [node('/b', same, 'Foo of b')], roadmap: true },
  )));

  it('tells two specs at the same path apart by their folder', () => {
    specs.focusSpec(same, '/b');
    expect(specs.focusedNode?.spec.title).toBe('Foo of b');
    expect([specs.focusedSpecPath, specs.focusedSpecFolder]).toEqual([same, '/b']);
  });

  it('takes the first folder that has the path when none is named', () => {
    specs.focusSpec(same);
    expect(specs.focusedNode?.spec.title).toBe('Foo of a');
    expect(specs.focusedSpecFolder).toBe('/a');
  });

  it('knows the roadmap of each folder', () => {
    specs.focusSpec('specs/README.md', '/b');
    expect(specs.focusedIndex?.workspace).toBe('/b');
    expect(specs.focusedNode).toBeUndefined();
  });

  it('lets a task take the focus', () => {
    specs.focusSpec(same, '/b');
    specs.focusTask('t1', 'Fix it', 'Fix the thing');
    expect([specs.focusedSpecPath, specs.focusedSpecFolder, specs.focusedTaskId, specs.focusedTaskPrompt]).toEqual(['', '', 't1', 'Fix the thing']);
  });
});

describe('loading the specs', () => {
  it('says why they are missing, and forgets it once they are there', async () => {
    let up = false;
    serve({ 'GET /api/specs/tree': () => (up ? answer({ workspace: '/a', nodes: [node('/a', 'specs/x.md', 'X')] }) : new Refusal(500, 'The folder cannot be read.')) });
    await specs.fetchTree();
    expect(specs.loaded).toBe(false);
    expect(specs.error).toBe('The folder cannot be read.');
    up = true;
    await specs.fetchTree();
    expect([specs.loaded, specs.error, specs.tree.length]).toEqual([true, '', 1]);
  });

  it('keeps the answer that was asked for last, whichever comes first', async () => {
    const answers: ((tree: SpecTree) => void)[] = [];
    serve({ 'GET /api/specs/tree': () => new Promise((done) => { answers.push(done); }) });
    const both = [specs.fetchTree(), specs.fetchTree()];
    await settle();
    answers[1](answer({ workspace: '/b', nodes: [node('/b', 'specs/new.md', 'New')] }));
    await settle();
    answers[0](answer({ workspace: '/a', nodes: [node('/a', 'specs/old.md', 'Old')] }));
    await Promise.all(both);
    expect(specs.tree.map((n) => n.spec.title)).toEqual(['New']);
  });

  it('belong to the workspace that is open, whichever page is shown', async () => {
    const config = useConfigStore();
    config.$patch({ server: { workspaces: ['/a'] } as never });
    specs.applyTree(answer());
    config.$patch({ server: { workspaces: ['/b'] } as never });
    expect(specs.loaded).toBe(false);
    specs.applyTree(answer({ workspace: '/b', nodes: [node('/b', 'specs/x.md', 'X')] }));
    expect(useToastStore().toasts).toEqual([]);
    specs.focusSpec('specs/x.md', '/b');
    config.$patch({ server: { workspaces: ['/a'] } as never });
    expect([specs.tree.length, specs.focusedSpecPath]).toEqual([0, '']);
  });
});

describe('specs that may be stale', () => {
  it('leaves out a path that two folders have, because the server does not say which one it means', async () => {
    specs.applyTree(answer(
      { workspace: '/a', nodes: [node('/a', 'specs/same.md', 'A'), node('/a', 'specs/one.md', 'One')] },
      { workspace: '/b', nodes: [node('/b', 'specs/same.md', 'B')] },
    ));
    serve({ 'GET /api/specs/stale-candidates': { candidates: ['specs/same.md', 'specs/one.md'].map((path) => ({ path, files: ['x.go'], reason: 'r' })) } });
    await specs.findStale();
    expect(specs.tree.filter((n) => specs.staleOf(n)).map((n) => n.spec.title)).toEqual(['One']);
  });
});

describe('the first spec of a workspace', () => {
  const messages = () => useToastStore().toasts.map((t) => t.message);
  const two = answer({ workspace: '/a', nodes: [node('/a', 'specs/local/foo.md', 'Foo'), node('/a', 'specs/local/bar.md', 'Bar')] });

  it('is not announced when the specs were there from the start', async () => {
    specs.applyTree(two);
    await settle();
    expect([specs.focusedSpecPath, ...messages()]).toEqual(['']);
  });

  it('is opened and announced when it appears in an empty workspace, once', async () => {
    specs.applyTree(answer());
    specs.applyTree(two);
    await settle();
    expect(specs.focusedSpecPath).toBe('specs/local/bar.md');
    expect(messages()).toEqual([expect.stringContaining('specs/local/bar.md')]);
    specs.applyTree(answer());
    specs.applyTree(two);
    expect(messages()).toHaveLength(1);
  });
});
