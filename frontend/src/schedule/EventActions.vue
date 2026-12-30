<script setup lang="ts">
// Changes or deletes the open event, when it is one that can be: one of a series
// alone, or all of it. An event that was made here is changed for all of its series.
import { computed } from 'vue';
import type { PlannedEvent } from '../api/types';
import { t } from '../i18n';
import { sentences } from '../lib/format';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import { useDialogStore } from '../ui/dialog';
import { deleteEvent, loadEvent, type Reach } from './changes';
import { eventTitle, OWN } from './entries';

const props = defineProps<{ event: PlannedEvent }>();
const emit = defineEmits<{ edit: [Reach]; deleted: [] }>();

const dialog = useDialogStore();
const own = computed(() => props.event.calendar === OWN);
const series = computed(() => !!props.event.occurrence);

const EDIT = [{ id: 'one', label: t('Event', { as: 'of a series' }) }, { id: 'all', label: t('Series') }] as const;
const menu = computed(() => (series.value
  ? [{ id: 'one' as const, label: t('Delete event'), icon: 'trash' as const, danger: true }, { id: 'all' as const, label: t('Delete series'), icon: 'trash' as const, danger: true }]
  : [{ id: 'all' as const, label: t('Delete'), icon: 'trash' as const, danger: true }]));

const deleting = useAction(async (reach: Reach) => {
  const loaded = own.value ? undefined : await loadEvent(props.event, reach);
  const sure = reach === 'one' || await dialog.confirm({
    title: t('Delete “{0}”?', eventTitle(loaded ?? props.event)),
    message: sentences(
      series.value ? t('This deletes all events of the series and their automations.') : t('This also deletes its automations.'),
      own.value ? '' : t('It is also deleted from the calendar.'),
    ),
    confirmLabel: t('Delete'), danger: true,
  });
  if (!sure) return;
  await deleteEvent(props.event, reach, loaded);
  emit('deleted');
}, { failed: t('The event was not deleted.') });
</script>

<template>
  <template v-if="event.id">
    <AppMenu v-if="series && !own" :items="[...EDIT]" label="Edit event" icon="edit" button-class="icon-btn sm" @select="emit('edit', $event)" />
    <button v-else type="button" class="icon-btn sm" title="Edit" aria-label="Edit event" @click="emit('edit', 'all')"><AppIcon name="edit" :size="14" /></button>
    <AppMenu :items="menu" label="More actions" button-class="icon-btn sm" :disabled="deleting.busy()" @select="deleting.run" />
  </template>
</template>
