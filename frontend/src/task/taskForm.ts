// What a person can set for a task, as the form holds it, and the requests that
// come of it. The same form makes a task, several at once or a routine, and
// changes a task that is still in the backlog.
import type { AttachedFile, Daily, Task } from '../api/types';
import type { TaskAbout } from '../api/types.gen';
import { USUAL } from '../agents/definitions';
import { idsOf } from '../attachments/files';
import { momentField, zoneHere } from '../lib/days';
import { instant } from '../lib/format';

/** By a press on Start, not before a moment, or again and again as a routine. */
export type Beginning = 'manual' | 'at' | 'repeat';

export interface TaskForm {
  /** The project it belongs to. A task that exists is moved elsewhere, see projects/. */
  project: string;
  prompt: string;
  /** What goes with the prompt: files that the server keeps already. */
  files: AttachedFile[];
  /** What outside of this computer the task is for. Such a task is one, and runs once. */
  about: TaskAbout | null;
  /** Each paragraph of the prompt is a task of its own. */
  split: boolean;
  criteria: string;
  /** The short name of the workflow, or '' for the one that the workspace has for new tasks. */
  workflow: string;
  tags: string[];
  dependsOn: string[];
  begin: Beginning;
  /** As the field for a date and a time has it: "2026-12-25T14:03", in local time. */
  at: string;
  /** Minutes between two runs of a routine. A time of day counts in its place. */
  every: number | null;
  daily: Daily | null;
  model: string;
  /** The program that a request has bound the task to, until another model is chosen. */
  harness: string;
  /** The budget. A number field gives '' while it is empty. */
  minutes: number | '';
  cost: number | '';
  /** Of the budget as well, for a task that has it from a request. It has no field. */
  tokens: number;
}

export const MOST_AT_ONCE = 50;

/** What a routine does until somebody chooses another time: a run each hour costs a lot. */
const everyMorning = (): Daily => ({ at: '09:00', days: [], zone: zoneHere() });

export function emptyForm(project = ''): TaskForm {
  return {
    project, prompt: '', files: [], about: null, split: false, criteria: '', workflow: '', tags: [], dependsOn: [], begin: 'manual', at: '', every: 60, daily: everyMorning(),
    harness: '', model: '', minutes: '', cost: '', tokens: 0,
  };
}

export function formOf(task: Task): TaskForm {
  const start = instant(task.scheduled_at);
  const at = Number.isNaN(start) ? '' : momentField(start);
  return {
    ...emptyForm(task.project),
    prompt: task.prompt, files: [...task.files ?? []], about: task.about ?? null, criteria: task.criteria ?? '', workflow: task.flow_id || USUAL, tags: [...task.tags ?? []], dependsOn: [...task.depends_on ?? []],
    begin: at ? 'at' : 'manual', at, harness: task.sandbox ?? '', model: task.model_override ?? '',
    minutes: task.budget?.minutes || '', cost: task.budget?.cost_usd || '', tokens: task.budget?.tokens ?? 0,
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
  if (form.begin === 'repeat' && !form.daily && !form.every) return 'Choose how often it should run.';
  if (form.begin === 'repeat' && form.daily && !form.daily.at) return 'Choose the time at which it should run.';
  if (form.split && form.begin !== 'repeat' && paragraphs(form.prompt).length > MOST_AT_ONCE) {
    return `At most ${MOST_AT_ONCE} tasks can be added at once.`;
  }
  if (Number(form.minutes) < 0 || Number(form.cost) < 0) return 'A budget cannot be below zero.';
  if (!Number.isInteger(Number(form.minutes))) return 'The minutes of the budget must be a whole number.';
  return '';
}

const says = (value: unknown) => !(value === null || value === '' || value === 0 || (typeof value === 'object' && !Object.keys(value).length));
const given = (all: object) => Object.fromEntries(Object.entries(all).filter(([, value]) => says(value)));

/** Every value that a task in the backlog can be given, in the words of the API. */
function values(form: TaskForm) {
  return {
    prompt: form.prompt.trim(),
    files: idsOf(form.files),
    about: form.about,
    criteria: form.criteria.trim(),
    flow: form.workflow,
    tags: form.tags,
    depends_on: form.dependsOn,
    scheduled_at: form.begin === 'at' ? new Date(form.at).toISOString() : null,
    model: form.model.trim(),
    sandbox: form.harness,
    budget: given({ minutes: Number(form.minutes), cost_usd: Number(form.cost), tokens: form.tokens }),
  };
}

/** When a routine runs, in the words of the API. */
export const timesOf = ({ daily, every }: Pick<TaskForm, 'daily' | 'every'>) => (daily ? { daily } : { interval_minutes: every });

/** The request that makes what the form describes. What was left empty is not in it. */
export function creationOf(form: TaskForm): { path: string; body: Record<string, unknown> } {
  const { depends_on, scheduled_at, about, flow, ...rest } = values(form);
  const common = { project: form.project, ...rest };
  if (form.begin === 'repeat') {
    return { path: '/routines', body: { ...given({ ...common, spawn_flow: flow }), ...timesOf(form) } };
  }
  // An issue has a title that people know. Any other task is named by what it says.
  const title = about?.kind === 'issue' ? about.title : '';
  const task = given({ ...common, title, about, depends_on, scheduled_at, flow });
  const prompts = form.split ? paragraphs(form.prompt) : [];
  if (prompts.length < 2) return { path: '/tasks', body: task };
  return { path: '/tasks/batch', body: { tasks: prompts.map((prompt) => ({ ...task, prompt })) } };
}

/** What the person has changed since the form was filled, for the server to change. */
export function changesOf(before: TaskForm, now: TaskForm): Record<string, unknown> {
  const [was, is] = [values(before), values(now)];
  return Object.fromEntries(Object.entries(is).filter(([key, value]) => JSON.stringify(value) !== JSON.stringify(was[key as keyof typeof was])));
}
