// The tasks: what they are, what belongs to one, and what a person does with it.
import type { ChangeSize, CommentList, Evidence, ShippingStage, Task, TaskPullRequests, TaskCommit, TaskDiff, TaskOversight, TurnUsageRecord } from '../../src/api/types.gen';
import { answerTo, recorded } from '../answers';
import { sizeOf } from '../diff';
import { notInDemo } from '../refusal';
import { FOLDER, type World, newID, now } from '../world';
import type { Table } from './table';

/** The title that the server would make from the beginning of a text. */
const titleFrom = (prompt: string) => {
  const line = prompt.trim().split('\n')[0].replace(/[`*#]/g, '').replace(/^\s*(?:- \[ \]|-)\s*/, '');
  return line.length > 60 ? `${line.slice(0, 57).trimEnd()}…` : line;
};

/** What a person can change about a task that waits to be started. */
const EDITED = ['prompt', 'criteria', 'flow', 'tags', 'depends_on', 'position', 'budget'] as const;

const CHECKED = { passed: 'done', running: 'runs', failed: 'failed', no_result: 'waits' } as const;

/** A task that nobody has started. */
export function newTask({ title, prompt, ...more }: Pick<Task, 'prompt'> & Partial<Task>): Task {
  return {
    id: newID(), title: title || titleFrom(prompt), prompt, execution_attempt: 1, status: 'backlog', session_id: null, result: null, stop_reason: null, turns: 0,
    usage: { input_tokens: 0, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 0 }, sandbox: 'claude', position: -1, created_at: now(), updated_at: now(), flow_id: 'implement', ...more,
  };
}

async function sizes(world: World) {
  const { sizes: known } = await answerTo('GET /tasks/sizes', '/tasks/sizes');
  const said: Record<string, ChangeSize> = { ...known };
  for (const { id } of world.tasks) {
    const diff = world.saidAt(`/tasks/${id}/diff`) as TaskDiff | undefined;
    if (diff) said[id] = sizeOf(diff.diff);
  }
  return said;
}

function search(tasks: Task[], q: string) {
  const words = q.toLowerCase();
  return tasks.flatMap((task) => {
    const field = (['title', 'prompt', 'result'] as const).find((name) => task[name]?.toLowerCase().includes(words));
    if (!field) return [];
    const text = task[field]!;
    const from = Math.max(0, text.toLowerCase().indexOf(words) - 40);
    return [{ ...task, matched_field: field, snippet: text.slice(from, from + 120) }];
  });
}

export const tasks: Table = {
  'GET /tasks': ({ world }, { query }) => world.tasks.filter((t) => !query.get('chat') || t.from_chat?.chat === query.get('chat')),
  'GET /tasks/{id}': async ({ world }, { at: { id } }) => world.tasks.find((t) => t.id === id) ?? answerTo('GET /tasks/{id}', `/tasks/${id}`),
  'GET /tasks/archived': (_, { query }) => (query.has('limit')
    ? answerTo('GET /tasks/archived', '/tasks/archived').then((page) => ({ ...page, tasks: page.tasks.slice(0, Number(query.get('limit'))) }))
    : answerTo('GET /tasks/archived', '/tasks/archived')),
  'GET /tasks/search': ({ world }, { query }) => search(world.tasks, query.get('q') ?? ''),
  'GET /tasks/sizes': async ({ world }) => ({ sizes: await sizes(world) }),
  'GET /tasks/to-look-at': () => ({ files: {} }),
  'GET /tasks/behind': async ({ world }) => {
    const { behind } = await answerTo('GET /tasks/behind', '/tasks/behind');
    return { behind: Object.fromEntries(Object.entries(behind).filter(([id]) => world.tasks.some((t) => t.id === id && t.status === 'waiting') && !world.saidAt(`/tasks/${id}/diff`))) };
  },

  // What belongs to one
  'GET /tasks/{id}/events': async ({ world }, { at: { id }, query }) => {
    const events = (await world.eventsOf(id)).filter((e) => e.id > Number(query.get('after')));
    return { events, next_after: events.at(-1)?.id ?? 0, has_more: false, total_filtered: events.length };
  },
  'GET /tasks/{id}/diff': ({ world }, { at: { id } }) => world.detail<TaskDiff>(id, 'diff'),
  'GET /tasks/{id}/comments': ({ world }, { at: { id } }) => world.detail<CommentList>(id, 'comments'),
  'GET /tasks/{id}/commits': ({ world }, { at: { id } }) => world.detail<TaskCommit[]>(id, 'commits'),
  'GET /tasks/{id}/evidence': ({ world }, { at: { id } }) => world.detail<Evidence>(id, 'evidence'),
  'GET /tasks/{id}/oversight': ({ world }, { at: { id } }) => world.detail<TaskOversight>(id, 'oversight'),
  'GET /tasks/{id}/pr': ({ world }, { at: { id } }) => world.detail<TaskPullRequests>(id, 'pr'),
  'GET /tasks/{id}/turn-usage': ({ world }, { at: { id } }) => world.detail<TurnUsageRecord[]>(id, 'turn-usage'),
  'GET /tasks/{id}/spans': ({ world }, { at: { id } }) => world.detail(id, 'spans'),
  'GET /tasks/{id}/shipping': ({ world }, { at: { id } }) => {
    const [{ folder, name: repository, branch, waiting }] = world.shipping.repositories;
    const change = waiting.find((c) => c.task?.id === id);
    if (!change) return { ways: [] };
    const stages = [{ name: 'branch', state: 'done' }, { name: 'checks', state: CHECKED[change.checks ?? 'passed'] }, { name: 'released', state: 'ahead' }] satisfies ShippingStage[];
    return { ways: [{ folder, repository, branch, commit: change.commit, stages, place: 0, pull: null }] };
  },

  // What a person does
  'POST /tasks': ({ world, board }, { body }) => {
    const { prompt, title, criteria, tags, depends_on } = body;
    const task = newTask({
      title, prompt, criteria, tags, depends_on, flow_id: body.flow || 'implement', project: body.project || undefined, scheduled_at: body.scheduled_at ?? undefined, from_chat: body.from_chat ?? undefined, budget: body.budget ?? undefined,
    });
    world.add(task);
    void world.happened(task.id, 'state_change', { from: '', to: 'backlog', trigger: 'user' });
    if (body.start) board.start(task.id);
    else board.automate();
    return world.task(task.id);
  },
  'PATCH /tasks/{id}': ({ world, board }, { at: { id }, body }) => {
    if (body.status === 'in_progress') {
      board.start(id);
      return world.task(id);
    }
    const task = world.task(id);
    if (body.status || body.archived || body.deleted === false || task.kind === 'routine') throw notInDemo();
    const change = Object.fromEntries(EDITED.filter((name) => body[name] !== undefined).map((name) => [name === 'flow' ? 'flow_id' : name, body[name] ?? undefined]));
    return world.change(id, change as Partial<Task>);
  },
  'POST /tasks/{id}/done': ({ board }, { at: { id } }) => { board.merge(id); return { status: 'committing' }; },
  'POST /tasks/{id}/stop': ({ board }, { at: { id } }) => { board.stop(id); return { status: 'waiting' }; },
  'POST /tasks/{id}/resume': ({ board }, { at: { id } }) => { board.resume(id); return { status: 'in_progress' }; },
  'POST /tasks/{id}/feedback': async ({ world, board }, { at: { id }, body }) => {
    const list = await world.detail<CommentList>(id, 'comments');
    const given = list.threads.filter((thread) => body.comments?.includes(thread.id));
    for (const thread of given) Object.assign(thread, { state: 'given', sent: thread.said.length });
    world.say(id, 'comments', list);
    board.reply(id, body.message, given);
    return { status: 'in_progress' };
  },
  'POST /tasks/{id}/comments': async ({ world }, { at: { id }, body: { text, folder, ...place } }) => {
    const list = await world.detail<CommentList>(id, 'comments');
    list.threads.push({ id: newID(), folder: folder || FOLDER, ...place, state: 'open', sent: 0, said: [{ id: newID(), text, at: now() }] });
    world.say(id, 'comments', list);
    return list;
  },
  'POST /tasks/{id}/sync': async ({ world }, { at: { id } }) => {
    world.say(id, 'diff', { ...await world.detail<TaskDiff>(id, 'diff'), behind_counts: {} });
    world.change(id, {});
    return { status: 'ok' };
  },
  'POST /tasks/{id}/seen': () => null,
  'POST /tasks/{id}/remarks/read': () => null,
};

/** The verdict of a check, which says something else once the agent has gone on. */
export const verdicts: Table = {
  'GET /tasks/{id}/hooks/{run}/verdict': async ({ world }, { at: { id, run } }) => {
    const name = `/tasks/${id}/hooks/${run}/verdict`;
    return (world.saidAt(name) ?? (await recorded(name))?.json) as never;
  },
};
