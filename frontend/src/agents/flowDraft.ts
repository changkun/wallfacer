// A fleet as it is read and edited: stages, one after the other, each with the
// agents that work at the same time. The server calls it a flow and lists its
// steps, each with the others it runs next to.
import type { Flow, FlowStep } from '../api/types';
import { shortNameProblem } from './shortName';

/**
 * How the agents share the work: in a fixed order, handed out by the first
 * agent, or handed on by every agent.
 */
export type Coordination = 'sequence' | 'lead' | 'mesh';

export function coordinationOf(flow: Pick<Flow, 'dynamic' | 'topology'>): Coordination {
  if (!flow.dynamic) return 'sequence';
  return flow.topology === 'mesh' ? 'mesh' : 'lead';
}

export interface Step {
  agent: string;
  /** Empty when there is no such agent. */
  name: string;
  /** Whether the run goes on when it fails. */
  optional: boolean;
  /** The agent whose answer it gets, or '' for the task itself. */
  from: string;
}

/** How often work can be handed on in a fleet that does not say it. */
export const DEFAULT_DEPTH = 3;

export interface FleetDraft {
  slug: string;
  name: string;
  description: string;
  isNew: boolean;
  /** A fixed order that is stored to run inside the server; saving it ends that. */
  inside: boolean;
  how: Coordination;
  /** How often in a row work can be handed on. */
  depth: number;
  stages: Step[][];
}

/** Steps that name each other, on either side, are one stage, as when the fleet runs. */
export function stagesOf(steps: readonly FlowStep[] | null | undefined): Step[][] {
  const all = steps ?? [];
  const beside = (a: FlowStep, b: FlowStep) => !!a.run_in_parallel_with?.includes(b.agent_slug) || !!b.run_in_parallel_with?.includes(a.agent_slug);
  const left = new Set(all);
  const stages: Step[][] = [];
  for (const first of all) {
    if (!left.delete(first)) continue;
    const stage = [first];
    for (const step of stage) for (const other of [...left]) if (beside(step, other) && left.delete(other)) stage.push(other);
    stage.sort((a, b) => all.indexOf(a) - all.indexOf(b));
    stages.push(stage.map((s) => ({ agent: s.agent_slug, name: s.agent_name ?? '', optional: !!s.optional, from: s.input_from ?? '' })));
  }
  return stages;
}

export function newFleet(): FleetDraft {
  return { slug: '', name: '', description: '', isNew: true, inside: false, how: 'sequence', depth: DEFAULT_DEPTH, stages: [] };
}

export function draftOf(flow: Flow): FleetDraft {
  return {
    slug: flow.slug, name: flow.name, description: flow.description ?? '', isNew: false, inside: !!flow.agentic && !flow.dynamic,
    how: coordinationOf(flow), depth: flow.max_handoff_depth || DEFAULT_DEPTH, stages: stagesOf(flow.steps),
  };
}

export function copyOf(flow: Flow): FleetDraft {
  return { ...draftOf(flow), slug: '', name: `${flow.name || flow.slug} (copy)`, isNew: true };
}

/** The body that saves it. */
export function bodyOf(draft: FleetDraft) {
  const planned = draft.how !== 'sequence';
  return {
    slug: draft.slug, name: draft.name.trim(), description: draft.description.trim(),
    // Only a fleet that plans itself runs inside the server, where nothing waits for review.
    agentic: planned, dynamic: planned, topology: draft.how === 'mesh' ? 'mesh' : 'orchestrator-worker',
    max_handoff_depth: draft.how === 'mesh' ? draft.depth : 0,
    steps: draft.stages.flatMap((stage) => stage.map((step) => ({
      agent_slug: step.agent, optional: step.optional,
      input_from: sourcesFor(draft.stages, step.agent).some((s) => s.agent === step.from) ? step.from : '',
      run_in_parallel_with: stage.filter((other) => other !== step).map((other) => other.agent),
    }))),
  };
}

export function problemOf(draft: FleetDraft, taken: ReadonlySet<string>): string {
  if (!draft.name.trim()) return 'Give the fleet a name.';
  const wrong = draft.isNew ? shortNameProblem(draft.slug, taken) : '';
  if (wrong) return wrong;
  const steps = draft.stages.flat();
  if (!steps.length) return 'Add at least one agent.';
  const missing = steps.find((s) => !s.name);
  if (missing) return `There is no agent “${missing.agent}” any more. Remove it from the fleet.`;
  return draft.how === 'mesh' && !(draft.depth > 0 && Number.isInteger(draft.depth)) ? 'The number of handoffs is a whole number from 1.' : '';
}

const stageOf = (stages: Step[][], agent: string) => stages.findIndex((stage) => stage.some((s) => s.agent === agent));

/** The steps whose answer an agent can get: those that are done before it starts. */
export function sourcesFor(stages: Step[][], agent: string): Step[] {
  return stages.slice(0, Math.max(0, stageOf(stages, agent))).flat();
}

// The changes below give new stages and leave the old ones as they are.

export function added(stages: Step[][], agent: { slug: string; title: string }): Step[][] {
  if (stageOf(stages, agent.slug) >= 0) return stages;
  return [...stages, [{ agent: agent.slug, name: agent.title || agent.slug, optional: false, from: '' }]];
}

export function removed(stages: Step[][], agent: string): Step[][] {
  const left = stages.map((stage) => stage.filter((s) => s.agent !== agent).map((s) => (s.from === agent ? { ...s, from: '' } : s)));
  return left.filter((stage) => stage.length);
}

/** One place earlier or later. A step that shares its stage gets one of its own on that side. */
export function moved(stages: Step[][], agent: string, by: -1 | 1): Step[][] {
  const i = stageOf(stages, agent);
  if (i < 0) return stages;
  const next = [...stages];
  if (stages[i].length > 1) {
    const own = stages[i].filter((s) => s.agent === agent);
    const rest = stages[i].filter((s) => s.agent !== agent);
    next.splice(i, 1, ...(by < 0 ? [own, rest] : [rest, own]));
  } else if (next[i + by]) {
    [next[i], next[i + by]] = [next[i + by], next[i]];
  }
  return next;
}

/** Into the stage before it. */
export function joined(stages: Step[][], agent: string): Step[][] {
  const i = stageOf(stages, agent);
  if (i < 1) return stages;
  const step = stages[i].find((s) => s.agent === agent)!;
  const next = stages.map((stage, j) => (j === i - 1 ? [...stage, step] : j === i ? stage.filter((s) => s !== step) : stage));
  return next.filter((stage) => stage.length);
}

/** To the front, where the agent stands that gets the task. */
export function leading(stages: Step[][], agent: string): Step[][] {
  const step = stages.flat().find((s) => s.agent === agent);
  if (!step) return stages;
  return [[step], ...stages.map((stage) => stage.filter((s) => s !== step)).filter((stage) => stage.length)];
}

export function changedStep(stages: Step[][], agent: string, change: Partial<Step>): Step[][] {
  return stages.map((stage) => stage.map((s) => (s.agent === agent ? { ...s, ...change } : s)));
}
