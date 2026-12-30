// The mark of an agent: an icon by the name that its file has, in the color of that icon, or the
// first letter of its name in the color of the name. An icon has its color so that the agents
// of one workflow can be told apart, which the color of a name does not promise.
import type { Agent } from '../api/types';
import { t } from '../i18n';
import { hueOf, HUES } from '../lib/hue';
import type { IconName } from '../ui/icons';

interface Look { label: string; hue: string }
const look = (label: string, hue: 1 | 2 | 3 | 4 | 5 | 6): Look => ({ label, hue: HUES[hue - 1] });

export const AGENT_ICONS = {
  code: look(t('Code'), 1), test: look(t('Test tube'), 3), review: look(t('Shield'), 5), bug: look(t('Bug'), 5), lock: look(t('Lock'), 4), docs: look(t('Book'), 6), plan: look(t('Page', { as: 'icon' }), 6),
  wand: look(t('Wand'), 2), search: look(t('Magnifier'), 2), eye: look(t('Eye'), 5), speed: look(t('Gauge'), 4), layers: look(t('Layers'), 3), terminal: look(t('Terminal'), 1),
  graph: look(t('Graph'), 6), shipping: look(t('Box'), 4), star: look(t('Star'), 4), window: look(t('Window'), 1), robot: look(t('Robot'), 2),
} as const satisfies Partial<Record<IconName, Look>>;

export type AgentIcon = keyof typeof AGENT_ICONS;

/** The icon that an agent names, unless the console does not have it. */
export const iconOf = (agent: { icon?: string } | undefined): AgentIcon | undefined => (agent?.icon && Object.hasOwn(AGENT_ICONS, agent.icon) ? agent.icon as AgentIcon : undefined);

export interface Mark { name: string; icon?: AgentIcon; hue: string }
export function markOf(agent: Pick<Agent, 'icon'> | undefined, name: string): Mark {
  const icon = iconOf(agent);
  return { name, icon, hue: icon ? AGENT_ICONS[icon].hue : hueOf(name) };
}
