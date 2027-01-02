// How a connection to another service stands, for the row that has it in the settings.
import { computed } from 'vue';
import { t } from '../i18n';
import type { Resource } from '../ui/resource';

/** Undefined for one that was never made. */
export const useConnectionState = (connection: Resource<{ connected: boolean; ended?: boolean }>) => computed(() => {
  const now = connection.data.value;
  if (!now) return connection.error.value ? { look: 'state-warn', label: t('Not loaded') } : undefined;
  if (now.ended) return { look: 'state-warn', label: t('Expired') };
  return now.connected ? { look: 'state-ok', label: t('Connected') } : undefined;
});
