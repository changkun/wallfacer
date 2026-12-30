// What most events do not have.
import { t } from '../i18n';
import { optionsOf } from '../task/options';
import type { IconName } from '../ui/icons';

const OF_ENTRY = {
  place: { label: t('Location'), icon: 'pin' },
  text: { label: t('Description'), icon: 'notes' },
} as const satisfies Record<string, { label: string; icon: IconName }>;
export type EntryOption = keyof typeof OF_ENTRY;

export const useEntryOptions = (has: () => Record<EntryOption, boolean>) => optionsOf(OF_ENTRY, has);
