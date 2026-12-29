// What most tasks do not need: a field is there once it has a value or was asked for, and
// leaves when it is closed without one.
import { computed, reactive } from 'vue';
import type { IconName } from '../ui/icons';

const OPTIONS = {
  tags: { label: 'Tags', icon: 'tag' },
  blockers: { label: 'Blocked by', icon: 'lock' },
  criteria: { label: 'Requirements', icon: 'list' },
  budget: { label: 'Budget', icon: 'speed' },
} as const satisfies Record<string, { label: string; icon: IconName }>;
export type OptionId = keyof typeof OPTIONS;

/** has says of each option that a form offers whether it has a value. */
export function useOptions(has: () => Partial<Record<OptionId, boolean>>) {
  /** The fields that somebody is in. An open one stays while its last value is taken out of it. */
  const open = reactive<Partial<Record<OptionId, boolean>>>({});
  const shows = (id: OptionId) => !!open[id] || !!has()[id];
  /** Those that can still be added. */
  const more = computed(() => (Object.keys(OPTIONS) as OptionId[]).filter((id) => id in has() && !shows(id)).map((id) => ({ id, ...OPTIONS[id] })));
  return reactive({ open, shows, more });
}
export type Options = ReturnType<typeof useOptions>;
