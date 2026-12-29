// What most events do not have: its field is there once it has a value or was asked for.
import { computed, reactive } from 'vue';
import type { Options } from '../task/options';
import type { IconName } from '../ui/icons';

const OPTIONS = {
  place: { label: 'Location', icon: 'pin' },
  text: { label: 'Description', icon: 'notes' },
} as const satisfies Record<string, { label: string; icon: IconName }>;
export type EntryOption = keyof typeof OPTIONS;

export function useEntryOptions(has: () => Record<EntryOption, boolean>, offered: () => boolean) {
  const open = reactive<Partial<Record<EntryOption, boolean>>>({});
  const shows = (id: EntryOption) => offered() && (!!open[id] || has()[id]);
  const more = computed(() => (Object.keys(OPTIONS) as EntryOption[]).filter((id) => offered() && !shows(id)).map((id) => ({ id, ...OPTIONS[id] })));
  /** For the line of options, which knows those of a task and does nothing with an ID but give it back. */
  const line = reactive({ open, shows, more }) as unknown as Options;
  return { open, shows, line };
}
