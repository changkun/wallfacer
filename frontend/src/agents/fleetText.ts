// What a fleet does, in words.
import type { Flow } from '../api/types';
import { coordinationOf, type Coordination, type Step } from './flowDraft';

export const WAYS: Record<Coordination, { label: string; hint: string }> = {
  sequence: { label: 'In a fixed order', hint: 'One after the other, or some at the same time. The task then waits for your review.' },
  lead: { label: 'The first agent hands out the work', hint: 'Experimental. It decides who does what. The task then waits for your review.' },
  mesh: { label: 'Every agent can hand on work', hint: 'Experimental. They decide among themselves. The task then waits for your review.' },
};

export const INSIDE = 'This is experimental. The agents run inside Wallfacer and need an API key for Claude, which you add in Settings > Models. They can read and write files and run commands, but not search the web.';

/** Agents whose work every task gets at its own time, so in a fixed order they start nothing. */
const FOR_EVERY_TASK: Record<string, string> = {
  title: 'Starts nothing here. A task gets its title when it is made.',
  oversight: 'Starts nothing here. A task gets its summary when it waits for review.',
  'commit-msg': 'Starts nothing here. The message is written when the task is committed.',
};
export const noteOf = (step: Step, how: Coordination) => (how === 'sequence' ? FOR_EVERY_TASK[step.agent] ?? '' : '');

/** What an agent starts from when nothing is chosen, where it is not just the task. */
export const DEFAULT_INPUT: Record<string, string> = { test: 'the task and the last answer' };

const DEFAULT_DEPTH = 3;

export function whatItDoes(flow: Flow): string {
  if (flow.slug === 'implement') {
    return 'The implementation agent works on the task, and the task then waits for your review. The testing agent starts when you or the automation ask for a test. The title, the summary and the commit message are written for every task at their own time.';
  }
  const how = coordinationOf(flow);
  if (how === 'lead') return 'The first agent gets the task and decides what it hands to the others. The task then waits for your review.';
  if (how === 'mesh') return `The first agent gets the task. Every agent can hand work to another one, up to ${flow.max_handoff_depth || DEFAULT_DEPTH} times in a row. The task then waits for your review.`;
  if (flow.agentic) return 'The agents work one after the other. The task then waits for your review.';
  const idle = (flow.steps ?? []).filter((s) => FOR_EVERY_TASK[s.agent_slug]).map((s) => s.agent_name || s.agent_slug);
  return 'The agents work one after the other in the folders of the task, and those side by side at the same time. The last answer is the result, and the task then waits for your review.'
    + (idle.length ? ` ${new Intl.ListFormat('en').format(idle)} ${idle.length > 1 ? 'start' : 'starts'} nothing here, because every task gets that work at its own time.` : '');
}
