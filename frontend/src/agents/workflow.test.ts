import { expect, test } from 'vitest';
import type { Flow, FlowStep } from '../api/types';
import {
  added, besides, bodyOf, changedStep, copyOf, inWords, joined, leading, moved, newWorkflow, problemOf, removed, sourcesFor, stageBefore, stagesOf, workflowOf, type Step,
} from './workflow';

const step = (agent_slug: string, over: Partial<FlowStep> = {}): FlowStep => ({ agent_slug, agent_name: agent_slug.toUpperCase(), ...over });
const flow = (over: Partial<Flow> = {}): Flow => ({ slug: 'mine', name: 'Mine', builtin: false, steps: [step('a'), step('b'), step('c')], ...over });
/** "a b,c" for a first and then b beside c. */
const plain = (stages: Step[][]) => stages.map((stage) => stage.map((s) => s.agent).join()).join(' ');
const stages = (text: string) => text.split(' ').map((stage) => stage.split(',').map((agent): Step => ({ agent, name: agent, optional: false, from: '', taskOnly: false, backTo: '', atMost: 3 })));

test('steps are one stage when one of them names the other, also over a third', () => {
  expect(plain(stagesOf([step('a'), step('b'), step('c', { run_in_parallel_with: ['b'] })]))).toBe('a b,c');
  expect(plain(stagesOf([step('a', { run_in_parallel_with: ['c'] }), step('b'), step('c', { run_in_parallel_with: ['d'] }), step('d')]))).toBe('a,c,d b');
  expect(stagesOf(null)).toEqual([]);
});

test('a workflow that is saved as it was keeps everything it had', () => {
  const body = bodyOf(workflowOf(flow({
    description: 'Finds and mends',
    steps: [step('a'), step('b', { optional: true, input_from: 'a', run_in_parallel_with: ['c'] }), step('c'), step('d', { back_to: 'b', at_most: 5 })],
  })), 'mine');
  expect(body).toMatchObject({ slug: 'mine', name: 'Mine', description: 'Finds and mends', dynamic: false });
  expect(body.steps).toEqual([
    { agent_slug: 'a', optional: false, input_from: '', task_only: false, back_to: '', at_most: 0, run_in_parallel_with: [] },
    { agent_slug: 'b', optional: true, input_from: 'a', task_only: false, back_to: '', at_most: 0, run_in_parallel_with: ['c'] },
    { agent_slug: 'c', optional: false, input_from: '', task_only: false, back_to: '', at_most: 0, run_in_parallel_with: ['b'] },
    { agent_slug: 'd', optional: false, input_from: '', task_only: false, back_to: 'b', at_most: 5, run_in_parallel_with: [] },
  ]);
});

test('agents that hand on work can go back to a fixed order', () => {
  const draft = workflowOf(flow({ dynamic: true, topology: 'mesh', max_handoff_depth: 5 }));
  expect(draft).toMatchObject({ how: 'mesh', depth: 5 });
  expect(bodyOf(draft, 'mine')).toMatchObject({ dynamic: true, topology: 'mesh', max_handoff_depth: 5 });
  expect(bodyOf({ ...draft, how: 'lead' }, 'mine')).toMatchObject({ dynamic: true, topology: 'orchestrator-worker', max_handoff_depth: 0 });
  expect(bodyOf({ ...draft, how: 'sequence' }, 'mine')).toMatchObject({ dynamic: false });
});

test('a step gets the answer of, and sends work back to, only one that is done before it', () => {
  const list = changedStep(stages('a b,c'), 'c', { from: 'b', backTo: 'b' });
  expect(sourcesFor(list, 'c').map((s) => s.agent)).toEqual(['a']);
  expect(bodyOf({ ...newWorkflow(), stages: list }, 'x').steps[2]).toMatchObject({ input_from: '', back_to: '', at_most: 0 });
  expect(removed(changedStep(stages('a b'), 'b', { from: 'a', backTo: 'a' }), 'a')).toEqual(stages('b'));
  // Where agents hand on work there is no order to go back in.
  expect(bodyOf({ ...newWorkflow(), how: 'lead', stages: changedStep(stages('a b'), 'b', { backTo: 'a' }) }, 'x').steps[1]).toMatchObject({ back_to: '', at_most: 0 });
});

test('agents are put in once, taken out, moved, joined and made the first', () => {
  expect(plain(added(stages('a c'), { slug: 'b', title: 'B' }, 1))).toBe('a b c');
  expect(plain(added(stages('a,b'), { slug: 'b', title: 'B' }, 0))).toBe('a,b');
  expect(plain(removed(stages('a b,c'), 'b'))).toBe('a c');
  expect(plain(moved(stages('a b,c'), 'a', 1))).toBe('b,c a');
  expect(plain(moved(stages('a b,c'), 'c', -1))).toBe('a c b');
  expect(plain(moved(stages('a b,c'), 'b', 1))).toBe('a c b');
  expect(plain(moved(stages('a b'), 'a', -1))).toBe('a b');
  expect(plain(joined(stages('a b c'), 'c'))).toBe('a b,c');
  expect(plain(joined(stages('a b'), 'a'))).toBe('a b');
  expect(plain(leading(stages('a b,c'), 'c'))).toBe('c a b');
  const [who, list] = [(steps: Step[]) => steps.map((s) => s.agent), stages('a b,c')];
  expect(['a', 'b', 'c'].map((agent) => [who(besides(list, agent)), who(stageBefore(list, agent))])).toEqual([[[], []], [['c'], ['a']], [['b'], ['a']]]);
});

test('a workflow is said in a few words', () => {
  expect(inWords(flow({ steps: [step('a'), step('b'), step('c', { run_in_parallel_with: ['b'] })] }))).toBe('A starts, then B and C');
  expect(inWords(flow({ steps: [step('a'), step('b'), step('c', { back_to: 'b' })] }))).toBe('A starts, then B, then C checks it');
  expect(inWords(flow({ steps: [step('a'), step('b', { run_in_parallel_with: ['a'] })] }))).toBe('A and B work at the same time');
  expect(inWords(flow({ steps: [step('a')] }))).toBe('A does the task');
  expect(inWords(flow({ steps: [] }))).toBe('No agents yet');
  expect(inWords(flow({ dynamic: true }))).toBe('A gives parts of the task to B and C');
  expect(inWords(flow({ dynamic: true, topology: 'mesh' }))).toBe('A, B and C hand the work to each other');
  expect(inWords(flow({ dynamic: true, steps: [step('a')] }))).toBe('A can split the task among several agents');
  expect(inWords(flow({ description: 'Finds and mends' }))).toBe('Finds and mends');
});

test('what keeps a workflow from being saved is said', () => {
  const draft = copyOf(flow());
  expect(draft).toMatchObject({ slug: '', name: 'Mine (copy)' });
  expect(problemOf(draft)).toBe('');
  expect(problemOf({ ...draft, name: ' ' })).toBe('Enter a name.');
  expect(problemOf({ ...draft, stages: [] })).toBe('Add at least one agent.');
  expect(problemOf({ ...draft, stages: changedStep(draft.stages, 'b', { name: '' }) })).toBe('The agent “b” no longer exists. Remove it.');
  expect(problemOf({ ...draft, how: 'mesh', depth: 0 })).toBe('Enter a limit of 1 or more.');
  // How often says nothing where the work is not sent back.
  expect(problemOf({ ...draft, stages: changedStep(draft.stages, 'b', { atMost: NaN }) })).toBe('');
});
