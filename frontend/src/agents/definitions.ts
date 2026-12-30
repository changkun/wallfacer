// The agents and the workflows that there are, and what one that a task names is called.
import type { Agent, Flow } from '../api/types';
import { call } from '../stores/call';
import { useResource } from '../ui/resource';

/** The workflow of a task for which nothing is chosen. */
export const USUAL = 'implement';

const ALONE = 'agent/';
/** The workflow in which one agent works alone. */
export const alone = (agent: string) => ALONE + agent;
/** The agent of such a workflow, or '' for any other. */
export const aloneIn = (workflow: string) => (workflow.startsWith(ALONE) ? workflow.slice(ALONE.length) : '');

export interface Definitions { agents: Agent[]; flows: Flow[] }

export const useDefinitions = () => useResource(async (signal): Promise<Definitions> => {
  const [agents, flows] = await Promise.all([call('GET /api/agents', { signal }), call('GET /api/flows', { signal })]);
  return { agents, flows };
});

/** Those that a person has made, which are what they can open, change and give a task to. */
export const ownAgents = (agents: readonly Agent[]) => agents.filter((a) => !a.builtin);
/** Those that a workflow can have: a person's own, and the one that does a task without instructions of its own. */
export const agentsForSteps = (agents: readonly Agent[]) => agents.filter((a) => !a.every_task);

/** The workflow with that short name, which can be one agent that works alone. */
export function flowOf({ agents, flows }: Definitions, workflow: string): Flow | undefined {
  const agent = agents.find((a) => a.slug === aloneIn(workflow));
  return agent ? { slug: workflow, name: agent.title, description: agent.description, builtin: true, steps: [{ agent_slug: agent.slug, agent_name: agent.title }] } : flows.find((f) => f.slug === workflow);
}

/** What a workflow is called, or its short name when it is gone. */
export const nameOf = (all: Definitions | undefined, workflow: string): string => (all && flowOf(all, workflow)?.name) || aloneIn(workflow) || workflow;
