// The agents and the workflows that there are, and what one that a task names is called.
import { api } from '../api/client';
import type { Agent, Flow } from '../api/types';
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
  const [agents, flows] = await Promise.all([
    api<Agent[] | null>('GET', '/api/agents', undefined, signal), api<Flow[] | null>('GET', '/api/flows', undefined, signal),
  ]);
  return { agents: agents ?? [], flows: flows ?? [] };
});

/** What a workflow is called, or its short name when it is gone. */
export function nameOf(all: Definitions | undefined, workflow: string): string {
  const agent = aloneIn(workflow);
  const found = agent ? all?.agents.find((a) => a.slug === agent)?.title : all?.flows.find((f) => f.slug === workflow)?.name;
  return found || agent || workflow;
}
