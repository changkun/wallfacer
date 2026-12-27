// What a fleet does, in words.
import type { Flow } from '../api/types';
import { coordinationOf, DEFAULT_DEPTH, type Coordination, type Step } from './flowDraft';

export const WAYS: Record<Coordination, { label: string; hint: string }> = {
  sequence: { label: 'In a fixed order', hint: 'One after the other, or some at the same time' },
  lead: { label: 'The first agent hands out the work', hint: 'Experimental' },
  mesh: { label: 'Every agent can hand on work', hint: 'Experimental' },
};

export const INSIDE = 'Experimental. The agents need an API key for Claude (Settings > Models), and cannot search the web.';

/** Agents whose work every task gets at its own time, so in a fixed order they start nothing. */
const FOR_EVERY_TASK: Record<string, string> = {
  title: 'Runs when a task is made',
  oversight: 'Runs when a task waits for review',
  'commit-msg': 'Runs when a task is committed',
};
export const noteOf = (step: Step, how: Coordination) => (how === 'sequence' ? FOR_EVERY_TASK[step.agent] ?? '' : '');

/** What an agent starts from when nothing is chosen, where it is not just the task. */
export const DEFAULT_INPUT: Record<string, string> = { test: 'the task and the last answer' };

export function whatItDoes(flow: Flow): string {
  if (flow.builtin && flow.description) return ''; // It says this itself.
  const how = coordinationOf(flow);
  if (how === 'lead') return 'The first agent gets the task and hands parts of it to the others.';
  if (how === 'mesh') return `The first agent gets the task. Each can hand work to another one, up to ${flow.max_handoff_depth || DEFAULT_DEPTH} times in a row.`;
  return 'The agents work one after the other. Those side by side work at the same time.';
}
