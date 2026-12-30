// An agent as the form holds it, and the request that saves it.
import type { Agent } from '../api/types';
import type { AgentDraft } from '../api/types.gen';
import { t } from '../i18n';
import type { BodyOf } from '../stores/call';

/** What an agent does with the files of a task. */
export type Files = 'change' | 'read' | 'none';

export interface AgentForm {
  title: string;
  description: string;
  /** The name of its icon, or '' for the first letter of its name. */
  icon: string;
  model: string;
  /** A program that its file names, until another model is chosen. */
  harness: string;
  files: Files;
  prompt: string;
}

/** The model of an agent that has none of its own. */
export const NO_MODEL = t('Same as the task');

const READ = 'workspace.read';
const WRITE = 'workspace.write';
export const FILES: readonly { value: Files; label: string }[] = [
  { value: 'change', label: t('Write') }, { value: 'read', label: t('Read-only') }, { value: 'none', label: t('None') },
];
export function filesOf({ capabilities: has }: Pick<Agent | AgentDraft, 'capabilities'>): Files {
  return has?.includes(WRITE) ? 'change' : has?.includes(READ) ? 'read' : 'none';
}

export function newAgent(): AgentForm {
  return { title: '', description: '', icon: '', model: '', harness: '', files: 'change', prompt: '' };
}
export function formOf(agent: Agent): AgentForm {
  return {
    title: agent.title, description: agent.description ?? '', icon: agent.icon ?? '', model: agent.model ?? '', harness: agent.harness ?? '',
    files: filesOf(agent), prompt: agent.prompt_tmpl ?? '',
  };
}
export const copyOf = (agent: Agent): AgentForm => ({ ...formOf(agent), title: t('{0} (copy)', agent.title || agent.slug) });
export const drafted = (draft: AgentDraft): AgentForm => ({ ...newAgent(), title: draft.title, description: draft.description, files: filesOf(draft), prompt: draft.prompt_tmpl });

/** The body that saves it under a short name. What the form does not show stays as it is in from. */
export function bodyOf(form: AgentForm, slug: string, from?: Agent) {
  const has = from?.capabilities ?? [];
  const asks: string[] = form.files === 'change' ? [WRITE] : form.files === 'read' ? [READ] : [];
  const capabilities = [...asks, ...has.filter((c) => c !== READ && c !== WRITE)];
  return {
    slug, title: form.title.trim(), description: form.description.trim(), icon: form.icon, model: form.model, harness: form.harness,
    prompt_tmpl: form.prompt, prompt_template_name: from?.prompt_template_name ?? '',
    multiturn: from?.multiturn ?? false, capabilities,
  } satisfies BodyOf<'PUT /api/agents/{slug}'>;
}
