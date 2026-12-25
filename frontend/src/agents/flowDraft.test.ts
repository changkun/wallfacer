import { expect, test } from 'vitest';
import type { Flow, FlowStep } from '../api/types';
import { added, bodyOf, changedStep, copyOf, draftOf, joined, leading, moved, newFleet, problemOf, removed, sourcesFor, stagesOf, type Step } from './flowDraft';

const step = (agent_slug: string, over: Partial<FlowStep> = {}): FlowStep => ({ agent_slug, agent_name: agent_slug.toUpperCase(), ...over });
const flow = (over: Partial<Flow> = {}): Flow => ({ slug: 'mine', name: 'Mine', builtin: false, steps: [step('a'), step('b'), step('c')], ...over });
/** "a b,c" for a first and then b beside c. */
const plain = (stages: Step[][]) => stages.map((stage) => stage.map((s) => s.agent).join()).join(' ');
const stages = (text: string) => text.split(' ').map((stage) => stage.split(',').map((agent) => ({ agent, name: agent, optional: false, from: '' })));

test('steps are one stage when one of them names the other, also over a third', () => {
  expect(plain(stagesOf([step('a'), step('b'), step('c', { run_in_parallel_with: ['b'] })]))).toBe('a b,c');
  expect(plain(stagesOf([step('a', { run_in_parallel_with: ['c'] }), step('b'), step('c', { run_in_parallel_with: ['d'] }), step('d')]))).toBe('a,c,d b');
  expect(stagesOf(null)).toEqual([]);
});

test('a fleet that is saved as it was keeps everything it had', () => {
  const body = bodyOf(draftOf(flow({
    description: 'Finds and mends',
    steps: [step('a'), step('b', { optional: true, input_from: 'a', run_in_parallel_with: ['c'] }), step('c')],
  })));
  expect(body).toMatchObject({ slug: 'mine', name: 'Mine', description: 'Finds and mends', agentic: false, dynamic: false });
  expect(body.steps).toEqual([
    { agent_slug: 'a', optional: false, input_from: '', run_in_parallel_with: [] },
    { agent_slug: 'b', optional: true, input_from: 'a', run_in_parallel_with: ['c'] },
    { agent_slug: 'c', optional: false, input_from: '', run_in_parallel_with: ['b'] },
  ]);
});

test('a fleet that goes back to a fixed order no longer runs inside the server', () => {
  const draft = draftOf(flow({ agentic: true, dynamic: true, topology: 'mesh', max_handoff_depth: 5 }));
  expect(draft).toMatchObject({ how: 'mesh', depth: 5 });
  expect(bodyOf(draft)).toMatchObject({ agentic: true, dynamic: true, topology: 'mesh', max_handoff_depth: 5 });
  expect(bodyOf({ ...draft, how: 'lead' })).toMatchObject({ agentic: true, dynamic: true, topology: 'orchestrator-worker', max_handoff_depth: 0 });
  expect(bodyOf({ ...draft, how: 'sequence' })).toMatchObject({ agentic: false, dynamic: false });
});

test('a step gets the answer only of one that is done before it', () => {
  const list = changedStep(stages('a b,c'), 'c', { from: 'b' });
  expect(sourcesFor(list, 'c').map((s) => s.agent)).toEqual(['a']);
  expect(bodyOf({ ...newFleet(), stages: list }).steps[2].input_from).toBe('');
  expect(removed(changedStep(stages('a b'), 'b', { from: 'a' }), 'a')).toEqual(stages('b'));
});

test('agents are added once, removed, moved, joined and made the first', () => {
  expect(plain(added(stages('a'), { slug: 'b', title: 'B' }))).toBe('a b');
  expect(plain(added(stages('a,b'), { slug: 'b', title: 'B' }))).toBe('a,b');
  expect(plain(removed(stages('a b,c'), 'b'))).toBe('a c');
  expect(plain(moved(stages('a b,c'), 'a', 1))).toBe('b,c a');
  expect(plain(moved(stages('a b,c'), 'c', -1))).toBe('a c b');
  expect(plain(moved(stages('a b,c'), 'b', 1))).toBe('a c b');
  expect(plain(moved(stages('a b'), 'a', -1))).toBe('a b');
  expect(plain(joined(stages('a b c'), 'c'))).toBe('a b,c');
  expect(plain(joined(stages('a b'), 'a'))).toBe('a b');
  expect(plain(leading(stages('a b,c'), 'c'))).toBe('c a b');
});

test('what keeps a fleet from being saved is said', () => {
  const taken = new Set(['mine']);
  const draft = { ...copyOf(flow()), slug: 'mine-copy' };
  expect(draft.name).toBe('Mine (copy)');
  expect(problemOf(draft, taken)).toBe('');
  expect(problemOf({ ...draft, name: ' ' }, taken)).toBe('Give the fleet a name.');
  expect(problemOf({ ...draft, slug: 'mine' }, taken)).toBe('This short name is already in use.');
  expect(problemOf({ ...draft, stages: [] }, taken)).toBe('Add at least one agent.');
  expect(problemOf({ ...draft, stages: changedStep(draft.stages, 'b', { name: '' }) }, taken)).toBe('There is no agent “b” any more. Remove it from the fleet.');
  // The fleet that is changed has its name already.
  expect(problemOf(draftOf(flow()), taken)).toBe('');
});
