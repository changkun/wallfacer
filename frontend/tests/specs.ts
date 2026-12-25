import type { SpecCommentThread, SpecHeader, SpecNode, SpecTree } from '../src/api/types';

/** A spec as the server sends it. The header can be given in part. */
export function aSpec(path: string, header: Partial<SpecHeader> = {}, node: Partial<SpecNode> = {}): SpecNode {
  return {
    path, children: null, is_leaf: true, depth: 0, dispatchable: false, blocked_by: null, ...node,
    spec: {
      title: path, status: 'drafted', depends_on: null, affects: null, effort: 'small', created: '2026-12-01', updated: '2026-12-02', author: 'ada',
      dispatched_task_id: null, path, track: path.split('/').length > 2 ? path.split('/')[1] : '', doc: false, ...header,
    },
  };
}

/** The specs of each folder, as the server answers. */
export function aTree(folders: Record<string, SpecNode[]>, roadmaps: string[] = []): SpecTree {
  const groups = Object.entries(folders).map(([workspace, nodes]) => ({
    workspace, label: workspace.split('/').pop()!, progress: null, nodes: nodes.map((n) => ({ ...n, workspace })),
    index: roadmaps.includes(workspace) ? { path: 'specs/README.md', workspace, title: 'Roadmap', modified: '2026-12-01T00:00:00Z' } : undefined,
  }));
  return { nodes: groups.flatMap((g) => g.nodes), progress: null, groups };
}

/** A thread of comments as the server sends it. */
export function aThread(over: Partial<SpecCommentThread> = {}): SpecCommentThread {
  const at = '2026-12-01T10:00:00Z';
  return {
    id: 't', org_id: '', workspace_id: '', spec_path: 'specs/a.md', anchor: {} as SpecCommentThread['anchor'], author_sub: 'someone', created_at: at,
    resolved: false, resolved_at: '', status: 'active', line: 1, orphaned: false, outdated: false,
    comments: [{ id: 'c', author_sub: 'someone', body: 'Why is that?', created_at: at } as never], ...over,
  };
}
