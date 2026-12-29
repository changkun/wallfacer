<script setup lang="ts">
// Changes or deletes the open event, when it is one that can be: one of a series
// alone, or all of it. An event that was made here is changed for all of its series.
import { computed } from 'vue';
import type { PlannedEvent } from '../api/types';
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

const EDIT = [{ id: 'one', label: 'Edit this event' }, { id: 'all', label: 'Edit all events' }] as const;
const menu = computed(() => (series.value
  ? [{ id: 'one' as const, label: 'Delete this event', icon: 'trash' as const, danger: true }, { id: 'all' as const, label: 'Delete all events', icon: 'trash' as const, danger: true }]
  : [{ id: 'all' as const, label: 'Delete event', icon: 'trash' as const, danger: true }]));

const deleting = useAction(async (reach: Reach) => {
  const loaded = own.value ? undefined : await loadEvent(props.event, reach);
  const sure = reach === 'one' || await dialog.confirm({
    title: `Delete “${eventTitle(loaded ?? props.event)}”?`,
    message: [
      series.value ? 'This deletes all events of the series and their automations.' : 'This also deletes its automations.',
      own.value ? '' : 'It is also deleted from the calendar.',
    ].filter(Boolean).join(' '),
    confirmLabel: 'Delete', danger: true,
  });
  if (!sure) return;
  await deleteEvent(props.event, reach, loaded);
  emit('deleted');
}, { failed: 'The event was not deleted.' });
</script>

<template>
  <template v-if="event.id">
    <AppMenu v-if="series && !own" :items="[...EDIT]" label="Edit event" icon="edit" button-class="icon-btn sm" @select="emit('edit', $event)" />
    <button v-else type="button" class="icon-btn sm" title="Edit" aria-label="Edit event" @click="emit('edit', 'all')"><AppIcon name="edit" :size="14" /></button>
    <AppMenu :items="menu" label="More actions" button-class="icon-btn sm" :disabled="deleting.busy()" @select="deleting.run" />
  </template>
</template>
