// What a person can set for a task, as the form holds it, and the requests that
// come of it. The same form makes a task, several at once or a routine, and
// changes a task that is still in the backlog.
import type { Task } from '../api/types';
import { instant } from '../lib/format';

/** By a press on Start, not before a moment, or again and again as a routine. */
export type Beginning = 'manual' | 'at' | 'repeat';

export interface TaskForm {
  prompt: string;
  /** Each paragraph of the prompt is a task of its own. */
  split: boolean;
  criteria: string;
  fleet: string;
  tags: string[];
  dependsOn: string[];
  begin: Beginning;
  /** As the field for a date and a time has it: "2026-12-25T14:03", in local time. */
  at: string;
  /** Minutes. */
  every: number | null;
  harness: string;
  model: string;
  /** Minutes; null for the default. */
  timeout: number | null;
  /** A number field gives '' while it is empty. */
  maxCost: number | '';
  maxTokens: number | '';
}

export const MOST_AT_ONCE = 50;

export function emptyForm(): TaskForm {
  return {
    prompt: '', split: false, criteria: '', fleet: 'implement', tags: [], dependsOn: [], begin: 'manual', at: '', every: 60,
    harness: '', model: '', timeout: null, maxCost: '', maxTokens: '',
  };
}

function localTime(at: string | undefined): string {
  const ms = instant(at);
  if (Number.isNaN(ms)) return '';
  return new Date(ms - new Date(ms).getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

export function formOf(task: Task): TaskForm {
  const at = localTime(task.scheduled_at);
  return {
    ...emptyForm(),
    prompt: task.prompt, criteria: task.criteria ?? '', tags: [...task.tags ?? []], dependsOn: [...task.depends_on ?? []],
    begin: at ? 'at' : 'manual', at, harness: task.sandbox ?? '', model: task.model_override ?? '', timeout: task.timeout || null,
    maxCost: task.max_cost_usd || '', maxTokens: task.max_input_tokens || '',
  };
}

/** The prompts in a text whose paragraphs are tasks. */
export function paragraphs(text: string): string[] {
  return text.split(/\n\s*\n/).map((p) => p.trim()).filter(Boolean);
}

/** Why the form cannot be sent yet, or ''. */
export function problemOf(form: TaskForm): string {
  if (!form.prompt.trim()) return 'Write what the agent should do.';
  if (form.begin === 'at' && Number.isNaN(Date.parse(form.at))) return 'Choose the day and the time it may start.';
  if (form.begin === 'repeat' && !form.every) return 'Choose how often it should run.';
  if (form.split && form.begin !== 'repeat' && paragraphs(form.prompt).length > MOST_AT_ONCE) {
    return `At most ${MOST_AT_ONCE} tasks can be added at once.`;
  }
  if (Number(form.maxCost) < 0 || Number(form.maxTokens) < 0) return 'A limit cannot be below zero.';
  if (!Number.isInteger(Number(form.maxTokens))) return 'The limit of input tokens must be a whole number.';
  return '';
}

/** Every value that a task in the backlog can be given, in the words of the API. */
function values(form: TaskForm) {
  return {
    prompt: form.prompt.trim(),
    criteria: form.criteria.trim(),
    tags: form.tags,
    depends_on: form.dependsOn,
    scheduled_at: form.begin === 'at' ? new Date(form.at).toISOString() : null,
    timeout: form.timeout ?? 0,
    model: form.model.trim(),
    sandbox: form.harness,
    max_cost_usd: Number(form.maxCost),
    max_input_tokens: Number(form.maxTokens),
  };
}

const says = (value: unknown) => !(value === null || value === '' || value === 0 || (Array.isArray(value) && !value.length));

/** The request that makes what the form describes. What was left empty is not in it. */
export function creationOf(form: TaskForm): { path: string; body: Record<string, unknown> } {
  const { depends_on, scheduled_at, ...common } = values(form);
  const given = (all: object) => Object.fromEntries(Object.entries(all).filter(([, value]) => says(value)));
  if (form.begin === 'repeat') {
    return { path: '/api/routines', body: { ...given(common), interval_minutes: form.every, spawn_flow: form.fleet } };
  }
  const task = { ...given({ ...common, depends_on, scheduled_at }), flow: form.fleet };
  if (!form.split) return { path: '/api/tasks', body: task };
  return { path: '/api/tasks/batch', body: { tasks: paragraphs(form.prompt).map((prompt) => ({ ...task, prompt })) } };
}

/** What the person has changed since the form was filled, for the server to change. */
export function changesOf(before: TaskForm, now: TaskForm): Record<string, unknown> {
  const [was, is] = [values(before), values(now)];
  return Object.fromEntries(Object.entries(is).filter(([key, value]) => JSON.stringify(value) !== JSON.stringify(was[key as keyof typeof was])));
}
