// What most tasks and events do not need: a field is there once it has a value or was asked for,
// and leaves when it is closed without one.
import { computed, reactive } from 'vue';
import { t } from '../i18n';
import type { IconName } from '../ui/icons';

export interface Options<Id extends string> {
  /** The fields that somebody is in. An open one stays while its last value is taken out of it. */
  open: Partial<Record<Id, boolean>>;
  shows: (id: Id) => boolean;
  /** Those that can still be added. */
  more: { id: Id; label: string; icon: IconName }[];
}

/** has says of each option that a form offers whether it has a value. */
export function optionsOf<Id extends string>(all: Record<Id, { label: string; icon: IconName }>, has: () => Partial<Record<Id, boolean>>): Options<Id> {
  const open = reactive({}) as Options<Id>['open'];
  const shows = (id: Id) => id in has() && (!!open[id] || !!has()[id]);
  const more = computed(() => (Object.keys(all) as Id[]).filter((id) => id in has() && !shows(id)).map((id) => ({ id, ...all[id] })));
  return { open, shows, get more() { return more.value; } };
}

const OF_TASK = {
  tags: { label: t('Tags'), icon: 'tag' },
  blockers: { label: t('Blocked by'), icon: 'lock' },
  criteria: { label: t('Requirements'), icon: 'list' },
  budget: { label: t('Budget'), icon: 'speed' },
  workflow: { label: t('Workflow'), icon: 'graph' },
} as const satisfies Record<string, { label: string; icon: IconName }>;

export const useOptions = (has: () => Partial<Record<keyof typeof OF_TASK, boolean>>) => optionsOf(OF_TASK, has);
