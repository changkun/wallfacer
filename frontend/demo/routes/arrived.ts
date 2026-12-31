// The issues and errors that are no task yet, and from where they come.
import type { InboxItem, InboxSources, ProductionError } from '../../src/api/types.gen';
import { answerTo } from '../answers';
import { notFound } from '../refusal';
import { arrived, ERROR, promptOf } from '../stories/arrived';
import type { World } from '../world';
import type { Table } from './table';
import { newTask } from './tasks';

/** What becomes of them in this visit. */
interface Decisions { waits: InboxItem[]; /** The error is ignored, or a task is for it. */ error: Partial<ProductionError>; sources: InboxSources }

const decisions = new WeakMap<World, Decisions>();

function of(world: World): Decisions {
  let known = decisions.get(world);
  if (!known) {
    const { id } = world.workspace.workspace;
    known = {
      waits: arrived(id, { id: '', name: 'General' }), error: {},
      sources: { held_by: '', sources: [
        { id: 'github', takes: 'ask', label: 'ready for agent', places: ['latere/agentlog'], connected: true, problem: '' },
        { id: 'linear', takes: 'off', label: '', places: [], connected: false, problem: '' },
        { id: 'errors', takes: 'ask', label: '', places: ['Sentry · agentlog/web'], connected: true, problem: '' },
      ] },
    };
    decisions.set(world, known);
  }
  return known;
}

export const waitingEvents = (world: World) => of(world).waits;

function decide(world: World, id: string): InboxItem {
  const its = of(world);
  const item = its.waits.find((one) => one.event?.id === id);
  if (!item) throw notFound();
  its.waits = its.waits.filter((one) => one !== item);
  return item;
}

export const events: Table = {
  'GET /inbox-sources': ({ world }) => of(world).sources,
  'PUT /inbox-sources/{source}': ({ world }, { at: { source }, body: { takes, label } }) => {
    const its = of(world);
    its.sources = { ...its.sources, sources: its.sources.sources.map((s) => (s.id === source ? { ...s, takes: label === '' ? 'off' : takes ?? s.takes, label: label ?? s.label } : s)) };
    return its.sources;
  },
  'POST /inbox-events/task': ({ world, board }, { body: { id } }) => {
    const item = decide(world, id);
    const { title, done } = item.event!.proposal!;
    const task = newTask({ title, prompt: promptOf(item), criteria: done.map((line) => `- ${line}`).join('\n') });
    world.add(task);
    if (item.kind === 'error') of(world).error = { waits: false, repair: { task: { id: task.id, title }, stage: 'in_work', tag: '', at: null } };
    board.automate();
    return world.task(task.id);
  },
  'POST /inbox-events/ignore': ({ world }, { body: { id } }) => {
    if (decide(world, id).kind === 'error') of(world).error = { waits: false, aside: true };
    return null;
  },
  'GET /production': async ({ world }) => {
    const state = await answerTo('GET /production', '/production');
    return { ...state, errors: state.errors.map((e) => (e.source === ERROR.source && e.fault.id === ERROR.id ? { ...e, ...of(world).error } : e)) };
  },
};
