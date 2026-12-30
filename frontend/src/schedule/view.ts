// The calendar as a list of the next days or as a week. Both show the same entries. The address
// names the view, so that a link can lead to an event in its week; without one, it is the view
// that the person chose last.
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { t } from '../i18n';
import { getStored, setStored } from '../lib/storage';

const KEY = 'wallfacer-schedule-view';
export const VIEWS = [{ value: 'list', label: t('List') }, { value: 'week', label: t('Week') }] as const;
export type CalendarView = (typeof VIEWS)[number]['value'];
const viewIn = (name: unknown) => VIEWS.find((v) => v.value === name)?.value;

export function useCalendarView() {
  const route = useRoute();
  const router = useRouter();
  const last = ref(viewIn(getStored(KEY)) ?? 'list');
  return computed<CalendarView>({
    get: () => viewIn(route.query.view) ?? last.value,
    set(view) {
      last.value = view;
      setStored(KEY, view);
      void router.replace({ query: { ...route.query, view } });
    },
  });
}
