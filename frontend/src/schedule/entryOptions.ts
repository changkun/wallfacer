// What most events do not have.
import { optionsOf } from '../task/options';
import type { IconName } from '../ui/icons';

const OF_ENTRY = {
  place: { label: 'Location', icon: 'pin' },
  text: { label: 'Description', icon: 'notes' },
} as const satisfies Record<string, { label: string; icon: IconName }>;
export type EntryOption = keyof typeof OF_ENTRY;

export const useEntryOptions = (has: () => Record<EntryOption, boolean>, offered: () => boolean) => optionsOf(OF_ENTRY, () => (offered() ? has() : {}));
