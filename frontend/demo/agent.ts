// An agent of the demo. It goes through steps that are written down, with a pause before each,
// and tells of them in the events in which the server tells of a real one.
import type { AgentEvent, Requirement } from '../src/api/types.gen';
import { FOLDER } from './world';

export type Step =
  | { think: string }
  | { say: string }
  | { read: string }
  | { search: string; in: string }
  | { edit: string; from: string; to: string }
  | { write: string; text: string }
  | { run: string; about: string; gives: string; fails?: true };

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
  /** Which one its agent uses. */
  model?: string;
}

export const MODEL = 'claude-opus-5-6';
const SECONDS = 14;
/** How much of the time goes into a step. */
const WEIGHT = { think: 1.2, say: 1, read: 0.7, search: 0.7, edit: 1.2, write: 1.4, run: 1.6 };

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

let tools = 0;

/** Does the work and tells of each step. Returns how to stop it; `done` is called when it has not been stopped. */
export function perform(work: Work, { say, done, folder = FOLDER }: { say: (event: AgentEvent) => void; done: () => void; folder?: string }): () => void {
  const events: { after: number; event: AgentEvent }[] = [];
  const { model = MODEL } = work;
  for (const step of work.steps) {
    const weight = WEIGHT[nameOf(step)];
    const use = useOf(step, folder);
    if ('think' in step) events.push({ after: weight, event: { kind: 'thinking', text: step.think } });
    if ('say' in step) events.push({ after: weight, event: { kind: 'assistant', text: step.say, model } });
    if (!use) continue;
    const id = `toolu_demo_${String(++tools).padStart(4, '0')}`;
    events.push({ after: weight / 2, event: { kind: 'tool_start', tool: { id, name: use.name, input: use.input }, model } });
    events.push({ after: weight / 2, event: { kind: 'tool_end', tool: { id, ...(use.failed ? { error: use.output } : { output: use.output }) } } });
  }
  events.push({ after: 1.4, event: { kind: 'assistant', text: work.answer, model } });
  events.push({ after: 0.1, event: { kind: 'result', text: work.answer, subtype: 'success', stop_reason: 'end_turn', usage: usageOf(work) } });

  const all = events.reduce((sum, { after }) => sum + after, 0);
  const unit = (work.seconds ?? SECONDS) * 1000 / all;
  let timer: ReturnType<typeof setTimeout>;
  function next() {
    const one = events.shift();
    if (!one) { done(); return; }
    timer = setTimeout(() => { say(one.event); next(); }, one.after * unit);
  }
  say({ kind: 'system_init', session_id: 'demo', model });
  next();
  return () => clearTimeout(timer);
}

/** What such a turn takes of a model. */
export const usageOf = ({ steps }: Work) => {
  const n = steps.length + 2;
  return { input_tokens: 90 * n, output_tokens: 410 * n, cache_read_tokens: 14_200 * n, cache_creation_tokens: 1300 * n, cost_usd: Math.round(n * 4.2) / 100 };
};
