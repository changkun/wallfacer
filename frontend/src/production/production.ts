// What is wrong with the released app of the open workspace, as its sources say it. The
// server asks them.
import { defineStore } from 'pinia';
import { computed, markRaw } from 'vue';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { Production, ProductionError, ProductionSource } from '../api/types.gen';
import { ago, plural } from '../lib/format';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import type { Fact } from '../shipping/facts';
import { useResource } from '../ui/resource';
import { useWaitingErrors } from './waiting';

export type State = Full<Production>;
export type ErrorNote = Full<ProductionError>;
export type Source = Full<ProductionSource>;

export const useProductionStore = defineStore('production', () => {
  const workspace = useOpenWorkspaceStore();
  const tasks = useTaskStore();
  const waiting = useWaitingErrors();
  // A task that is for an error, lands or is taken back changes the answer.
  const states = computed(() => tasks.tasks.map((t) => `${t.id}:${t.status}`).join());
  const now = useResource(
    (signal) => api<State>('GET', inWorkspace('/production'), undefined, signal),
    { reloadOn: [states, () => waiting.count], forgetOn: [() => workspace.id] },
  );
  // Its parts are refs, which the store would take out.
  return { now: markRaw(now) };
});

export const errorPath = (note: ErrorNote) => inWorkspace(`/production/sources/${note.source}/errors/${encodeURIComponent(note.fault.id)}`);

/** An address without what every address begins with. */
export const shortAddress = (address: string) => address.replace(/^https?:\/\//, '').replace(/\/$/, '');

/** "Sentry, acme", "tally.example", "npm run errors" */
export function nameOf(source: Source): string {
  if (source.kind === 'address') return shortAddress(source.address ?? '');
  if (source.kind === 'command') return source.command ?? '';
  return ['Sentry', source.organization, source.project, source.environment].filter(Boolean).join(', ');
}

/** The addresses that do not answer. */
export function downOf(state: State): { note: ErrorNote; source: Source }[] {
  return state.errors.flatMap((note) => {
    const source = state.sources.find((s) => s.source.id === note.source)?.source;
    return source?.kind === 'address' ? { note, source } : [];
  });
}

/** With what an error came: "since v0.8.0 of tally, probably from “Weekly report”". Nothing when that is not known. */
export function originOf(note: ErrorNote): string {
  const { since, tasks, likely } = note;
  if (!since) return '';
  const came = since.tag ? `since ${since.tag}${since.repository ? ` of ${since.repository}` : ''}` : `since “${since.landing}”`;
  if (likely && since.landing !== tasks[0]?.title) return `${came}, probably from “${tasks[0]!.title}”`;
  return tasks.length > 1 ? `${came}, which has ${plural(tasks.length, 'task')}` : came;
}

/** Whether somebody has to do something about it: nobody works on it, or the repair did not help. */
export const waitsForMe = ({ repair, aside }: ErrorNote) => !aside && (!repair || repair.stage === 'back');

/** The task whose work can be taken back: the only one that can be the reason. */
export const culpritOf = ({ repair, tasks }: ErrorNote) => (!repair && tasks.length === 1 ? tasks[0] : undefined);

const sentence = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

/** How an error stands. */
export function errorFact(note: ErrorNote, now: number): Fact {
  const { repair, aside, fault } = note;
  if (aside) return { dot: 'none', text: 'Put aside' };
  if (!repair) return { dot: 'err', text: sentence(originOf(note)) || `First ${ago(fault.first, now)}` };
  const version = repair.tag ? ` in ${repair.tag}` : '';
  switch (repair.stage) {
    case 'in_work': return { dot: 'run', text: `“${repair.task.title}” is for it` };
    case 'landed': return { dot: 'warn', text: 'Repaired, not released yet' };
    case 'released': return { dot: 'run', text: `Repaired${version}, released ${ago(repair.at, now)}` };
    case 'gone': return { dot: 'ok', text: `Gone since ${repair.tag || ago(repair.at, now)}` };
    case 'back': return { dot: 'err', text: `Happened again after the repair${version}` };
  }
}

/** What there is to say while nothing is wrong. */
export function allIsWell(state: State): string {
  const down = downOf(state).map((d) => d.source);
  const answering = state.sources.filter((s) => s.source.kind === 'address' && s.known_at && !s.problem && !down.includes(s.source)).map((s) => nameOf(s.source));
  const others = state.sources.some((s) => s.source.kind !== 'address' && s.known_at);
  return [answering.length && `${answering.join(' and ')} ${answering.length > 1 ? 'answer' : 'answers'}.`, others && 'There are no new errors.'].filter(Boolean).join(' ');
}
