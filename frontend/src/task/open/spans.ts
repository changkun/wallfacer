// Where the time of a task went: the steps that the server has timed, on an
// axis of working time. The hours in which the task waited for its user, or for
// its turn, are left out of the axis; otherwise one long night would press all
// the work into a corner of it.
import type { SpanResult, Task, TurnUsageRecord } from '../../api/types';
import type { LandingStep } from '../../api/types.gen';
import { t } from '../../i18n';
import { instant } from '../../lib/format';
import { ACTIVITY, labelOf } from '../../lib/labels';
import { costOfTurns, turnName } from '../turns';

export type StepKind = 'agent' | 'test' | 'git' | 'other';

export interface Step {
  id: string;
  name: string;
  kind: StepKind;
  /** When it began, and how long it took so far. */
  at: number;
  ms: number;
  running: boolean;
  /** Begun, and never ended: the server was stopped in the middle of it. */
  broken: boolean;
  /** Where it lies on the axis, in milliseconds of working time. */
  offset: number;
  /** What the turn cost, in dollars. */
  cost?: number;
}

export interface Timeline {
  steps: Step[];
  /** The length of the axis: the time in which something was done. */
  working: number;
}

/** A step of git that took less has done nothing, such as the push of work that stays here. */
const MOMENT = 50;

const lasted = (span: SpanResult) => instant(span.ended_at) - instant(span.started_at);

/** The server's own name of a step, as a person would say it; null for one that is no step of its own. */
function named({ phase, label }: SpanResult, agentOf: Around['agentOf'], inTurn: () => boolean): { name: string; kind: StepKind; turn?: number } | null {
  switch (phase) {
    case 'agent_turn': {
      const turn = Number(/_(\d+)$/.exec(label)?.[1]) || undefined;
      const test = label.startsWith('test_');
      return { name: turnName(turn, { test, agent: turn ? agentOf(turn) : '' }), kind: test ? 'test' : 'agent', turn };
    }
    // The process of an agent. That of a turn is inside the turn.
    case 'container_run':
      // That of a review had no turn in earlier versions.
      return ['implementation', 'hook', 'test', 'testing'].includes(label) || (label === 'review' && inTurn()) ? null : { name: labelOf(ACTIVITY, label, t('Other agent')), kind: 'other' };
    case 'worktree_setup': return { name: t('Setup', { as: 'step' }), kind: 'git' };
    case 'hook': return { name: label, kind: 'other' };
    case 'worktree_cleanup': return { name: t('Cleanup'), kind: 'git' };
    default: return null; // waiting is not work, and writing the board to a file takes no time
  }
}

// --- A landing ----------------------------------------------------------------
// The server times each of its steps, and in between it waits for its turn. For a
// person all of it is one thing: the work was accepted, and got to its place.

const BEGINS: LandingStep = 'commit';
const PUBLISHES: LandingStep = 'publish';
/** The last one, once every folder has the work. The removal of the working copy is timed on its own. */
const ENDS = 'cleanup';

/** The spans of each landing. */
function landingsOf(spans: SpanResult[]): SpanResult[][] {
  const landings: SpanResult[][] = [];
  for (const span of spans.filter((s) => s.phase === 'commit')) {
    if (span.label === BEGINS || !landings.length) landings.push([]);
    landings.at(-1)!.push(span);
  }
  return landings;
}

/** What came of the landing that began at a time, when the next one began at another. */
function landingName(spans: SpanResult[], next: number, { merges = [], commit_hashes = {} }: Around['task']): string {
  const merge = merges.find(({ at }) => instant(at) >= instant(spans[0].started_at) && instant(at) < next);
  if (Object.values(merge?.pulls ?? {}).some((p) => p.merged)) return t('Merge the pull request');
  if (spans.some((s) => s.label === PUBLISHES && !(lasted(s) < MOMENT))) return t('Commit and push');
  // A task of an earlier version has its commits and not the times at which they landed.
  if (merge || (!merges.length && Object.keys(commit_hashes).length)) return t('Commit and merge');
  return spans.some((s) => s.label === ENDS) ? t('Check for changes') : t('Commit');
}

export interface Around {
  now: number;
  /** Whether something works on the task right now. */
  working: boolean;
  /** Earlier steps belong to an attempt that was given up. */
  since: number;
  /** The name of the agent in a turn, or '' where one agent does all of them. */
  agentOf: (turn: number) => string;
  /** What has landed of it, and who has worked on it. */
  task: Pick<Task, 'merges' | 'commit_hashes' | 'steps'>;
}

export function timelineOf(all: SpanResult[], usage: TurnUsageRecord[], { now, working, since, agentOf, task }: Around): Timeline {
  const costs = costOfTurns(usage, since, task.steps);
  const spans = all.filter((s) => instant(s.started_at) >= since);
  const parts: { of: Step; at: number; ms: number }[] = [];
  /** Adds a step that was done in the time of some spans, and in between them not. */
  function add(name: string, kind: StepKind, done: SpanResult[], cost?: number) {
    const at = instant(done[0].started_at);
    const step: Step = { id: `${done[0].phase}:${done[0].label}:${at}`, name, kind, at, ms: 0, running: false, broken: false, offset: 0, cost };
    for (const span of done) {
      const open = Number.isNaN(instant(span.ended_at));
      const ms = open ? (working ? Math.max(0, now - instant(span.started_at)) : 0) : Math.max(0, lasted(span));
      step.ms += ms;
      step.running ||= open && working;
      step.broken ||= open && !working;
      parts.push({ of: step, at: instant(span.started_at), ms });
    }
    return step;
  }
  const landings = landingsOf(spans);
  const turns = spans.filter((s) => s.phase === 'agent_turn');
  const steps = [
    ...spans.flatMap((span) => {
      const what = named(span, agentOf, () => turns.some((t) => instant(t.started_at) <= instant(span.started_at) && !(instant(t.ended_at) < instant(span.started_at))));
      return what ? [add(what.name, what.kind, [span], what.turn ? costs.get(what.turn) : undefined)] : [];
    }),
    ...landings.flatMap((landing, i) => {
      const done = landing.filter((s) => s.label !== ENDS);
      return done.length ? [add(landingName(landing, instant(landings[i + 1]?.[0].started_at) || Infinity, task), 'git', done)] : [];
    }),
  ];

  // Go through the parts in time and take out what lies between them.
  let [covered, reached] = [0, -Infinity];
  for (const { of, at, ms } of parts.sort((a, b) => a.at - b.at)) {
    if (at > reached) {
      if (at === of.at) of.offset = covered;
      reached = at;
    } else if (at === of.at) {
      of.offset = covered - (reached - at);
    }
    const further = at + ms - reached;
    if (further > 0) { covered += further; reached += further; }
  }
  const worth = (s: Step) => s.ms >= MOMENT || s.running || s.broken || s.kind === 'agent' || s.kind === 'test';
  return { steps: steps.filter(worth).sort((a, b) => a.at - b.at), working: covered };
}
