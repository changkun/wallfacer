// An agent of the demo. It goes through steps that are written down, with a pause before each,
// and tells of them in the events in which the server tells of a real one.
import type { AgentAction, AgentEvent, Requirement } from '../src/api/types.gen';
import { FOLDER, now } from './world';

export type Step =
  | { think: string }
  | { say: string }
  | { read: string }
  | { search: string; in: string }
  | { edit: string; from: string; to: string }
  | { write: string; text: string }
  | { run: string; about: string; gives: string; fails?: true }
  /** The end of a tool that the recording has the beginning of. */
  | { end: string; gives: string };

/** What an agent does in one turn, and what there is after it. */
export interface Work {
  steps: Step[];
  /** What it says at the end. */
  answer: string;
  /** What the agent says to a comment on a line, by the text of the comment. */
  replies?: Record<string, string>;
  /** The change of the task after this turn, from the one before it. */
  diff?: (before: string) => string;
  evidence?: Requirement[];
  /** What a commit of it is called. */
  commit?: string;
  /** For how long it works. */
  seconds?: number;
  /** It has begun before the demo was opened, so its first step is under way at once. */
  begun?: true;
  /** Which one its agent uses. */
  model?: string;
}

/** Some steps of a turn that goes on after them. */
export type Part = Omit<Work, 'answer'>;

export const MODEL = 'claude-opus-5-6';
const SECONDS = 14;
/** How much of the time goes into a step. */
const WEIGHT = { think: 1.2, say: 1, read: 0.7, search: 0.7, edit: 1.2, write: 1.4, run: 1.6, end: 0.4 };
/** How much of that goes by before it takes up its tool. */
const BEFORE = 0.3;

const nameOf = (step: Step) => Object.keys(step)[0] as keyof typeof WEIGHT;

/** The tool that a step uses, what it is given and what it gives back. */
function useOf(step: Step, folder: string): { name: string; input: object; output: string; failed?: true } | null {
  const at = (path: string) => `${folder}/${path}`;
  if ('read' in step) return { name: 'Read', input: { file_path: at(step.read) }, output: '' };
  if ('search' in step) return { name: 'Grep', input: { pattern: step.search, path: at(step.in) }, output: '' };
  if ('edit' in step) return { name: 'Edit', input: { file_path: at(step.edit), old_string: step.from, new_string: step.to }, output: 'The file has been updated.' };
  if ('write' in step) return { name: 'Write', input: { file_path: at(step.write), content: step.text }, output: 'The file has been created.' };
  if ('run' in step) return { name: 'Bash', input: { command: step.run, description: step.about }, output: step.gives, failed: step.fails };
  return null;
}

/** What the server says of an agent that uses a tool on something. */
const uses = (tool: string, on: string): AgentAction => ({ tool, on, since: now() });
const thinks = (): AgentAction => ({ since: now() });
function actionOf(step: Step): AgentAction | undefined {
  if ('read' in step) return uses('Read', step.read);
  if ('search' in step) return uses('Grep', step.search);
  if ('edit' in step) return uses('Edit', step.edit);
  if ('write' in step) return uses('Write', step.write);
  if ('run' in step) return uses('Bash', step.run);
  return undefined;
}
/** The server shows an action for this long at least, and leaves out a thought that is shorter. */
const ACTION_MS = 1000;

let tools = 0;

interface Performance {
  say: (event: AgentEvent) => void;
  /** What the agent does from now on, or nothing when its turn is over. */
  does?: (action?: AgentAction) => void;
  done: () => void;
  folder?: string;
  /** A command that runs all the while, and is what it does whenever it does nothing else. */
  during?: string;
  /** It goes on after its first step when this is fulfilled. */
  goes?: Promise<void>;
}

/** Does the work and tells of each step. Returns how to stop it; `done` is called when it has not been stopped. */
export function perform(work: Work | Part, { say, does = () => {}, done, folder = FOLDER, during, goes = Promise.resolve() }: Performance): () => void {
  const events: { after: number; event: AgentEvent; step?: Step }[] = [];
  const idle = () => (during ? uses('Bash', during) : thinks());
  const { model = MODEL } = work;
  for (const step of work.steps) {
    const weight = WEIGHT[nameOf(step)];
    const use = useOf(step, folder);
    if ('think' in step) events.push({ after: weight, event: { kind: 'thinking', text: step.think } });
    if ('say' in step) events.push({ after: weight, event: { kind: 'assistant', text: step.say, model } });
    if ('end' in step) events.push({ after: weight, event: { kind: 'tool_end', tool: { id: step.end, output: step.gives } } });
    if (!use) continue;
    const id = `toolu_demo_${String(++tools).padStart(4, '0')}`;
    events.push({ after: weight * BEFORE, event: { kind: 'tool_start', tool: { id, name: use.name, input: use.input }, model }, step });
    events.push({ after: weight * (1 - BEFORE), event: { kind: 'tool_end', tool: { id, ...(use.failed ? { error: use.output } : { output: use.output }) } } });
  }
  if ('answer' in work) {
    events.push({ after: 1.4, event: { kind: 'assistant', text: work.answer, model } });
    events.push({ after: 0.1, event: { kind: 'result', text: work.answer, subtype: 'success', stop_reason: 'end_turn', usage: usageOf(work) } });
  }

  const all = events.reduce((sum, { after }) => sum + after, 0);
  const unit = (work.seconds ?? SECONDS) * 1000 / all;
  let timer: ReturnType<typeof setTimeout>;
  let stopped = false;
  function tell({ event, step }: typeof events[number]) {
    say(event);
    const action = step && actionOf(step);
    if (action) does(action);
    else if (event.kind === 'result') does();
    else if (events[0]?.step === undefined || events[0].after * unit >= ACTION_MS) does(idle());
  }
  function next() {
    const one = events.shift();
    if (!one) { done(); return; }
    timer = setTimeout(() => { tell(one); next(); }, one.after * unit);
  }
  say({ kind: 'system_init', session_id: 'demo', model });
  does(idle());
  if (work.begun) tell(events.shift()!);
  void goes.then(() => { if (!stopped) next(); });
  return () => { stopped = true; clearTimeout(timer); };
}

/** What such a turn takes of a model. */
export const usageOf = ({ steps }: Part) => {
  const n = steps.length + 2;
  return { input_tokens: 90 * n, output_tokens: 410 * n, cache_read_tokens: 14_200 * n, cache_creation_tokens: 1300 * n, cost_usd: Math.round(n * 4.2) / 100 };
};
