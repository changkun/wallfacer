// What a person can set for a task, as the form holds it, and the requests that
// come of it. The same form makes a task, several at once or a routine, and
// changes a task that is still in the backlog.
import type { AttachedFile, Daily, Task } from '../api/types';
import type { BatchTaskInput, HarnessID, Routine, TaskAbout } from '../api/types.gen';
import { USUAL } from '../agents/definitions';
import { idsOf } from '../attachments/files';
import { t } from '../i18n';
import { momentField, zoneHere } from '../lib/days';
import { instant } from '../lib/format';
import { getStored, setStored } from '../lib/storage';
import { call, type BodyOf } from '../stores/call';
import { dependencies } from './dependencies';

/** By a later press on Start, as soon as it is added, not before a moment, or again and again as a routine. */
export type Beginning = 'later' | 'now' | 'at' | 'repeat';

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
  harness: HarnessID;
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
    project, prompt: '', files: [], about: null, split: false, criteria: '', workflow: '', tags: [], dependsOn: [], begin: 'later', at: '', every: 60, daily: everyMorning(),
    harness: '', model: '', minutes: '', cost: '', tokens: 0,
  };
}

const START_KEY = 'wallfacer-new-task-start';
/** Later and Now are a habit, which the browser keeps. A date and a repetition are of one task. */
export function keepStart(way: Beginning) {
  if (way === 'later' || way === 'now') setStored(START_KEY, way);
}
/** What a new task begins with: nothing, and the start that the person chose the last time. */
export const newForm = (project: string): TaskForm => ({ ...emptyForm(project), begin: getStored(START_KEY) === 'now' ? 'now' : 'later' });

export function formOf(task: Task): TaskForm {
  const start = instant(task.scheduled_at);
  const at = Number.isNaN(start) ? '' : momentField(start);
  return {
    ...emptyForm(task.project),
    prompt: task.prompt, files: [...task.files ?? []], about: task.about ?? null, criteria: task.criteria ?? '', workflow: task.flow_id || USUAL, tags: [...task.tags ?? []], dependsOn: [...task.depends_on ?? []],
    begin: at ? 'at' : 'later', at, harness: task.sandbox ?? '', model: task.model_override ?? '',
    minutes: task.budget?.minutes || '', cost: task.budget?.cost_usd || '', tokens: task.budget?.tokens ?? 0,
  };
}

/** The prompts in a text whose paragraphs are tasks. */
export function paragraphs(text: string): string[] {
  return text.split(/\n\s*\n/).map((p) => p.trim()).filter(Boolean);
}

/** Why the form cannot be sent yet, or ''. */
export function problemOf(form: TaskForm): string {
  if (!form.prompt.trim()) return t('Describe the task.');
  if (form.begin === 'at' && Number.isNaN(Date.parse(form.at))) return t('Choose a date and time.');
  if (form.begin === 'repeat' && !form.daily && !form.every) return t('Choose how often it runs.');
  if (form.begin === 'repeat' && form.daily && !form.daily.at) return t('Choose a time.');
  if (form.split && form.begin !== 'repeat' && paragraphs(form.prompt).length > MOST_AT_ONCE) {
    return t('You can add up to {0} tasks at once.', MOST_AT_ONCE);
  }
  if (Number(form.minutes) < 0 || Number(form.cost) < 0) return t('The budget cannot be negative.');
  if (!Number.isInteger(Number(form.minutes))) return t('Enter whole minutes.');
  return '';
}

type Find = Parameters<typeof dependencies>[1];
/** Whether a task that is open blocks it. */
export const isBlocked = (form: Pick<TaskForm, 'dependsOn'>, find: Find) => dependencies({ depends_on: form.dependsOn }, find).some((d) => d.state !== 'done');
/** Whether an agent begins with it as soon as it is added. */
export const startsNow = (form: Pick<TaskForm, 'begin' | 'dependsOn'>, find: Find) => form.begin === 'now' && !isBlocked(form, find);

const says = (value: unknown) => !(value === null || value === '' || value === 0 || (typeof value === 'object' && !Object.keys(value).length));
const filtered = <T extends object>(all: T, stays: (key: keyof T) => boolean) =>
  Object.fromEntries(Object.entries(all).filter(([key]) => stays(key as keyof T))) as Partial<T>;
const given = <T extends object>(all: T) => filtered(all, (key) => says(all[key])) as { [K in keyof T]?: NonNullable<T[K]> };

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

/** What makes a routine. What was left empty is not in it. */
function routineOf(form: TaskForm): BodyOf<'POST /routines'> {
  const { prompt, flow, files, criteria, tags, model, sandbox, budget } = values(form);
  return { prompt, ...given({ project: form.project, files, criteria, tags, model, sandbox, budget, spawn_flow: flow }), ...timesOf(form) };
}

function taskOf(form: TaskForm): BodyOf<'POST /tasks'> & BatchTaskInput {
  const { prompt, about, ...rest } = values(form);
  // An issue has a title that people know. Any other task is named by what it says.
  return { prompt, ...given({ ...rest, project: form.project, about, title: about?.kind === 'issue' ? about.title : '' }) };
}

/** Makes what the form describes: a routine, a task, or one for each paragraph. With start, agents begin with the tasks, now or when there is room. Answers the routine, if it is one. */
export async function create(form: TaskForm, start = false): Promise<Routine | null> {
  if (form.begin === 'repeat') return call('POST /routines', { body: routineOf(form) });
  const task = taskOf(form);
  const prompts = form.split ? paragraphs(form.prompt) : [];
  if (prompts.length < 2) await call('POST /tasks', { body: { ...task, ...(start && { start }) } });
  else await call('POST /tasks/batch', { body: { tasks: prompts.map((prompt) => ({ ...task, prompt })), ...(start && { start }) } });
  return null;
}

/** What the person has changed since the form was filled, for the server to change. */
export function changesOf(before: TaskForm, now: TaskForm): Partial<ReturnType<typeof values>> {
  const [was, is] = [values(before), values(now)];
  return filtered(is, (key) => JSON.stringify(is[key]) !== JSON.stringify(was[key]));
}
