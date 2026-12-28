// Where the time of a task went: the steps that the server has timed, on an
// axis of working time. The hours in which the task waited for its user, or for
// its turn, are left out of the axis; otherwise one long night would press all
// the work into a corner of it.
import type { SpanResult, TurnUsageRecord } from '../../api/types';
import { instant } from '../../lib/format';
import { ACTIVITY, labelOf } from '../../lib/labels';
import { costOfTurns } from '../turns';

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

const COMMIT: Record<string, string> = {
  stage: 'Commit the changes',
  rebase_merge: 'Rebase and merge',
};

/** The server's own name of a step, as a person would say it; null for one that is no step of its own. */
function named({ phase, label }: SpanResult, agentOf: Around['agentOf']): { name: string; kind: StepKind; turn?: number } | null {
  switch (phase) {
    case 'agent_turn': {
      const turn = Number(/_(\d+)$/.exec(label)?.[1]) || undefined;
      const test = label.startsWith('test_');
      const agent = turn && agentOf(turn);
      return { name: agent || `Turn ${turn ?? ''}${test ? ', test' : ''}`.replace('Turn ,', 'Turn,').trim(), kind: test ? 'test' : 'agent', turn };
    }
    // The process of an agent. That of a turn is inside the turn.
    case 'container_run':
      return ['implementation', 'test', 'testing'].includes(label) ? null : { name: labelOf(ACTIVITY, label, 'Another agent'), kind: 'other' };
    case 'worktree_setup': return { name: 'Set up the working copy', kind: 'git' };
    case 'worktree_cleanup': return { name: 'Remove the working copy', kind: 'git' };
    // The removal of the working copy is timed on its own.
    case 'commit': return label === 'cleanup' ? null : { name: COMMIT[label] ?? (label.startsWith('push_') ? `Push ${label.slice(5)}` : 'Commit'), kind: 'git' };
    default: return null; // waiting is not work, and writing the board to a file takes no time
  }
}

export interface Around {
  now: number;
  /** Whether something works on the task right now. */
  working: boolean;
  /** Earlier steps belong to an attempt that was given up. */
  since: number;
  /** The name of the agent in a turn, or '' where one agent does all of them. */
  agentOf: (turn: number) => string;
}

export function timelineOf(spans: SpanResult[], usage: TurnUsageRecord[], { now, working, since, agentOf }: Around): Timeline {
  const costs = costOfTurns(usage, since);
  const steps: Step[] = [];
  spans.forEach((span, i) => {
    const what = named(span, agentOf);
    const at = instant(span.started_at);
    if (!what || Number.isNaN(at) || at < since) return;
    const end = instant(span.ended_at);
    const open = Number.isNaN(end);
    steps.push({
      id: `${span.phase}:${span.label}:${i}`, name: what.name, kind: what.kind, at,
      ms: open ? (working ? Math.max(0, now - at) : 0) : Math.max(0, end - at),
      running: open && working, broken: open && !working, offset: 0,
      cost: what.turn ? costs.get(what.turn) : undefined,
    });
  });
  steps.sort((a, b) => a.at - b.at);

  // Go through the steps in time and take out what lies between them.
  let [covered, reached] = [0, -Infinity];
  for (const step of steps) {
    if (step.at > reached) {
      step.offset = covered;
      reached = step.at;
    } else {
      step.offset = covered - (reached - step.at);
    }
    const further = step.at + step.ms - reached;
    if (further > 0) { covered += further; reached += further; }
  }
  return { steps, working: covered };
}
