// An agent as the form holds it, and the request that saves it.
import type { Agent } from '../api/types';
import { shortNameProblem } from './shortName';

export interface AgentForm {
  slug: string;
  title: string;
  description: string;
  model: string;
  /** A program that its file names, until another model is chosen. */
  harness: string;
  /** Whether it gets the folders of the task. */
  folders: boolean;
  prompt: string;
}

const READ = 'workspace.read';
const WRITE = 'workspace.write';
export const usesFolders = (agent: Agent) => !!agent.capabilities?.some((c) => c === READ || c === WRITE);

export function newAgent(): AgentForm {
  return { slug: '', title: '', description: '', model: '', harness: '', folders: true, prompt: '' };
}
export function formOf(agent: Agent): AgentForm {
  return {
    slug: agent.slug, title: agent.title, description: agent.description ?? '', model: agent.model ?? '', harness: agent.harness ?? '',
    folders: usesFolders(agent), prompt: agent.prompt_tmpl ?? '',
  };
}
export function copyOf(agent: Agent): AgentForm {
  return { ...formOf(agent), slug: '', title: `${agent.title || agent.slug} (copy)` };
}

/** The body that saves it. What the form does not show stays as it is in from. */
export function bodyOf(form: AgentForm, from?: Agent) {
  const has = from?.capabilities ?? [];
  let capabilities = has;
  if (!form.folders) capabilities = has.filter((c) => c !== READ && c !== WRITE);
  else if (!has.includes(READ) && !has.includes(WRITE)) capabilities = [...has, WRITE];
  return {
    slug: form.slug, title: form.title.trim(), description: form.description.trim(), model: form.model, harness: form.harness,
    prompt_tmpl: form.prompt, prompt_template_name: from && !from.builtin ? from.prompt_template_name ?? '' : '',
    multiturn: from?.multiturn ?? false, capabilities,
  };
}

/** What is wrong with it, or ''. taken are the short names of the others, for a new one. */
export function problemOf(form: AgentForm, taken?: ReadonlySet<string>): string {
  if (!form.title.trim()) return 'Give the agent a name.';
  return taken ? shortNameProblem(form.slug, taken) : '';
}
