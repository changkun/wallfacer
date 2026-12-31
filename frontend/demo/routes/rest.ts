// The other parts of the console that change with the state, and those that answer to a question.
import type { GraphNode, InboxItem, ShippingComing, Task, TaskStatus } from '../../src/api/types.gen';
import { answerTo } from '../answers';
import { computer, PERSON, PARALLEL } from '../computer';
import { listDocs, searchDocs } from '../docs';
import { notInDemo } from '../refusal';
import { type World, now } from '../world';
import { waitingEvents } from './arrived';
import { openIn } from './notes';
import type { Table } from './table';

const PROJECT = { id: '', name: 'General' };
const failedCheck = (task: Task) => task.hooks?.find((run) => run.outcome === 'failed' || run.outcome === 'impossible');

function ofTask(world: World, task: Task): InboxItem {
  const failed = failedCheck(task);
  const why = task.status === 'failed' ? 'The task failed' : failed ? `“${failed.name}” failed` : 'Waiting for you';
  return { id: task.id, kind: 'task', workspace: world.workspace.workspace.id, project: PROJECT, title: task.title ?? '', why, at: task.updated_at, path: `/board?task=${task.id}`, repository: null, task: structuredClone(task) };
}

function ofPull(world: World, change: ShippingComing): InboxItem[] {
  const { pull } = change;
  const [{ folder, name, branch, known_at }] = world.shipping.repositories;
  // One of a task is said with it.
  if (!pull || !change.waits || change.task) return [];
  const why = pull.waits_for_me ? 'Waiting for your review' : pull.ready ? 'Ready to merge' : 'Changes requested';
  return [{
    id: `pull ${pull.number}`, kind: 'change', workspace: world.workspace.workspace.id, project: null, title: pull.title, why, at: known_at ?? now(), path: `/shipping/review?${new URLSearchParams({ folder, number: String(pull.number) })}`,
    repository: { folder, name, branch }, change: structuredClone(change),
  }];
}

/** A note that proposes something. */
async function ofNote(world: World, item: InboxItem): Promise<InboxItem[]> {
  const open = await openIn(world, item.path.split('/').at(-1) ?? '');
  return open ? [{ ...item, why: `${open} proposal${open > 1 ? 's' : ''}` }] : [];
}

async function inbox(world: World): Promise<InboxItem[]> {
  const { items } = await answerTo('GET /api/inbox', '/api/inbox');
  return [
    ...world.tasks.filter((t) => t.kind !== 'routine' && (t.status === 'waiting' || t.status === 'failed')).map((t) => ofTask(world, t)),
    ...waitingEvents(world),
    ...[...world.shipping.coming, ...world.shipping.others].flatMap((c) => ofPull(world, c)),
    ...(await Promise.all(items.filter((i) => i.kind === 'note').map((i) => ofNote(world, i)))).flat(),
  ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
}

/** The map of the plan with the tasks as they are now. */
async function graph(world: World, archived: boolean) {
  const known = await answerTo('GET /graph', archived ? '/graph?archived=1' : '/graph');
  const status = new Map<string, TaskStatus>(world.tasks.map((t) => [`task:${t.id}`, t.status]));
  const nodes = known.nodes.map((node) => ({ ...node, status: status.get(node.id) ?? node.status }));
  const its = new Set(nodes.map((n) => n.id));
  const added = world.tasks.filter((t) => t.kind !== 'routine' && !its.has(`task:${t.id}`)).map((t): GraphNode => ({ id: `task:${t.id}`, kind: 'task', label: t.title ?? '', status: t.status, ref: t.id }));
  const isOver = (id: string) => ['done', 'complete'].includes(nodes.find((n) => n.id === id)?.status ?? '');
  return { nodes: [...nodes, ...added], edges: known.edges, blocked: known.blocked.filter((id) => known.edges.some((e) => e.to === id && e.kind === 'task_dep' && !isOver(e.from))) };
}

export const rest: Table = {
  'GET /api/config': () => computer(),
  'GET /api/auth/{account}/status': async (_, { at: { account } }) => {
    const status = await answerTo('GET /api/auth/{account}/status', `/api/auth/${account}/status`);
    return status.email ? { ...status, email: PERSON.email } : status;
  },
  'GET /api/env': async () => ({ ...await answerTo('GET /api/env', '/api/env'), latere_api_key: 'lat_...demo', max_parallel_tasks: PARALLEL }),
  'GET /api/me': () => PERSON,
  'GET ': ({ world }) => world.workspace,
  'PATCH /projects/{project}': ({ world }, { body: { alone } }) => {
    if (typeof alone !== 'boolean') throw notInDemo();
    world.project.alone = alone;
    world.projectChanged();
    return { ...world.project };
  },
  'PUT /automation': ({ world, board }, { body }) => {
    const { automation } = world.workspace;
    for (const name of ['autoimplement', 'autosubmit'] as const) if (typeof body[name] === 'boolean') automation[name] = body[name];
    world.workspaceChanged();
    board.automate();
    return automation;
  },
  'GET /api/inbox': async ({ world }) => ({ items: await inbox(world), unread: [] }),
  'GET /api/notices': ({ world }) => ({ notices: world.notices }),
  'POST /api/notices/used': () => null,
  'POST /api/workspaces/{id}/open': ({ world }) => world.workspace,
  'GET /graph': ({ world }, { query }) => graph(world, query.has('archived')),
  'GET /stats': (_, { query }) => answerTo('GET /stats', query.has('days') ? '/stats?days=30' : '/stats'),
  'GET /debug/spans': (_, { query }) => answerTo('GET /debug/spans', query.has('days') ? '/debug/spans?days=30' : '/debug/spans'),
  'GET /routines/runs': () => answerTo('GET /routines/runs', '/routines/runs'),
  'GET /api/schedule': async (_, { query }) => {
    const all = await answerTo('GET /api/schedule', '/api/schedule');
    const [from, to] = ['from', 'to'].map((name) => Date.parse(query.get(name) ?? ''));
    return { ...all, events: all.events.filter((e) => !(Date.parse(e.end) < from) && !(Date.parse(e.start) > to)) };
  },
  'GET /api/schedule/search': async (_, { query }) => {
    const { events } = await answerTo('GET /api/schedule', '/api/schedule');
    const words = (query.get('q') ?? '').toLowerCase();
    return events.filter((e) => e.title.toLowerCase().includes(words)).slice(0, 20);
  },
  'GET /api/docs': () => listDocs(),
  'GET /api/docs-search': (_, { query }) => searchDocs(query.get('q') ?? ''),
};
