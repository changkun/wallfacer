// A workflow as it is read and edited: stages, one after the other, each with the
// agents that work at the same time. The server calls it a flow and lists its
// steps, each with the others it runs next to.
import type { Agent, Flow, FlowStep } from '../api/types';
import { t, tn } from '../i18n';
import { listed } from '../lib/format';
import type { BodyOf } from '../stores/call';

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
  /** The one agent whose answer it gets, or '' for the answers of all before it. */
  from: string;
  /** Whether it gets the task and no answers. */
  taskOnly: boolean;
  /** The agent that gets the work again when this one finds it wanting, or '' for one that does not judge. */
  backTo: string;
  /** How often it can send the work back. */
  atMost: number;
}

/** How often work can be handed on, and sent back, in a workflow that does not say it. */
export const DEFAULT_DEPTH = 3;
export const DEFAULT_ROUNDS = 3;
export const MOST_ROUNDS = 10;

export interface Workflow {
  /** Empty for one that is not saved yet. */
  slug: string;
  name: string;
  description: string;
  how: Coordination;
  /** How often in a row work can be handed on. */
  depth: number;
  stages: Step[][];
}

/** Steps that name each other, on either side, are one stage, as when the workflow runs. */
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
    stages.push(stage.map((s) => ({
      agent: s.agent_slug, name: s.agent_name ?? '', optional: !!s.optional, from: s.input_from ?? '', taskOnly: !!s.task_only, backTo: s.back_to ?? '', atMost: s.at_most || DEFAULT_ROUNDS,
    })));
  }
  return stages;
}

export function newWorkflow(): Workflow {
  return { slug: '', name: '', description: '', how: 'sequence', depth: DEFAULT_DEPTH, stages: [] };
}

export function workflowOf(flow: Flow): Workflow {
  return {
    slug: flow.slug, name: flow.name, description: flow.description ?? '',
    how: coordinationOf(flow), depth: flow.max_handoff_depth || DEFAULT_DEPTH, stages: stagesOf(flow.steps),
  };
}

export function copyOf(flow: Flow): Workflow {
  return { ...workflowOf(flow), slug: '', name: t('{0} (copy)', flow.name || flow.slug) };
}

/** The body that saves it under a short name. What does not fit the order any more is left out. */
export function bodyOf(draft: Workflow, slug: string) {
  const planned = draft.how !== 'sequence';
  const before = (step: Step, other: string) => (!planned && sourcesFor(draft.stages, step.agent).some((s) => s.agent === other) ? other : '');
  return {
    slug, name: draft.name.trim(), description: draft.description.trim(),
    dynamic: planned, topology: draft.how === 'mesh' ? 'mesh' : 'orchestrator-worker',
    max_handoff_depth: draft.how === 'mesh' ? draft.depth : 0,
    steps: draft.stages.flatMap((stage) => stage.map((step) => ({
      agent_slug: step.agent, optional: step.optional, input_from: step.taskOnly ? '' : before(step, step.from),
      task_only: !planned && step.taskOnly && !!sourcesFor(draft.stages, step.agent).length,
      back_to: before(step, step.backTo), at_most: before(step, step.backTo) ? step.atMost : 0,
      run_in_parallel_with: stage.filter((other) => other !== step).map((other) => other.agent),
    }))),
  } satisfies BodyOf<'PUT /api/flows/{slug}'>;
}

/** Why it cannot be saved, or ''. */
export function problemOf(draft: Workflow): string {
  if (!draft.name.trim()) return t('Enter a name.');
  const steps = draft.stages.flat();
  if (!steps.length) return t('Add at least one agent.');
  const missing = steps.find((s) => !s.name);
  if (missing) return t('The agent “{0}” no longer exists. Remove it.', missing.agent);
  return draft.how === 'mesh' && !(Number.isInteger(draft.depth) && draft.depth > 0) ? t('Enter a limit of 1 or more.') : '';
}

/** What the agent of a step is called, or its short name when there is none any more. */
export const agentOf = (step: Pick<Step, 'agent' | 'name'>): string => step.name || step.agent;

/** What happens to a task in it, in one sentence for a list: as somebody has described it, or else who works on the task and how. */
export function inWords(flow: Flow): string {
  if (flow.description) return flow.description;
  const stages = stagesOf(flow.steps);
  const how = coordinationOf(flow);
  const [first, ...others] = stages.flat().map(agentOf);
  if (!first) return t('No agents yet');
  if (how === 'lead') return others.length ? t('{0} gives parts of the task to {1}', first, listed(others)) : t('{0} can split the task among several agents', first);
  if (!others.length) return t('{0} does the task', first);
  if (how === 'mesh') return t('{0} hand the work to each other', listed([first, ...others]));
  if (stages.length === 1) return t('{0} work at the same time', listed([first, ...others]));
  return stages.map((stage, i) => {
    const [who, several] = [listed(stage.map(agentOf)), stage.length > 1];
    if (!i) return several ? t('{0} start', who) : t('{0} starts', who);
    if (!stage.every((step) => step.backTo)) return t('then {0}', who);
    return several ? t('then {0} check it', who) : t('then {0} checks it', who);
  }).join(t(', ', { as: 'between clauses' }));
}

/** Who has the work at one time, on its way from the task to the person. */
export interface Leg {
  steps: Step[];
  /** They get parts of it from the agent before them, who decides what each one does and gets their answers. */
  handedOut: boolean;
}
export function legsOf(stages: Step[][], how: Coordination): Leg[] {
  if (how === 'sequence') return stages.map((steps) => ({ steps, handedOut: false }));
  const [first, ...others] = stages.flat();
  return [...(first ? [{ steps: [first], handedOut: false }] : []), ...(others.length ? [{ steps: others, handedOut: true }] : [])];
}

/** Where work goes that does not pass an agent, and how often, or '' for one that does not judge it. */
export function wayBack(step: Step, stages: Step[][], how: Coordination): string {
  const to = how === 'sequence' ? sourcesFor(stages, step.agent).find((s) => s.agent === step.backTo) : undefined;
  return to ? tn(step.atMost, 'Back to {1}, at most {0} time', 'Back to {1}, at most {0} times', agentOf(to)) : '';
}

const stageOf = (stages: Step[][], agent: string) => stages.findIndex((stage) => stage.some((s) => s.agent === agent));

/** The steps that are done before an agent starts. It can get their answers, and send work back to them. */
export function sourcesFor(stages: Step[][], agent: string): Step[] {
  return stages.slice(0, Math.max(0, stageOf(stages, agent))).flat();
}

// The changes below give new stages and leave the old ones as they are.

/** With an agent as a stage of its own, which becomes the one at the given place. */
export function added(stages: Step[][], agent: Pick<Agent, 'slug' | 'title'>, at: number): Step[][] {
  if (stageOf(stages, agent.slug) >= 0) return stages;
  return stages.toSpliced(at, 0, [{ agent: agent.slug, name: agent.title || agent.slug, optional: false, from: '', taskOnly: false, backTo: '', atMost: DEFAULT_ROUNDS }]);
}

export function removed(stages: Step[][], agent: string): Step[][] {
  const forgets = (s: Step) => ({ ...s, from: s.from === agent ? '' : s.from, backTo: s.backTo === agent ? '' : s.backTo });
  const left = stages.map((stage) => stage.filter((s) => s.agent !== agent).map(forgets));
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

/** Those that work at the same time. */
export const besides = (stages: Step[][], agent: string): Step[] => (stages[stageOf(stages, agent)] ?? []).filter((s) => s.agent !== agent);
/** Those of the stage before it, which it can join. */
export const stageBefore = (stages: Step[][], agent: string): Step[] => stages[stageOf(stages, agent) - 1] ?? [];

export function changedStep(stages: Step[][], agent: string, change: Partial<Step>): Step[][] {
  return stages.map((stage) => stage.map((s) => (s.agent === agent ? { ...s, ...change } : s)));
}
