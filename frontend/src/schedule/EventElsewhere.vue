<script setup lang="ts">
// The way to an event in its own calendar, with why it cannot be changed here.
import { computed } from 'vue';
import type { Calendar, PlannedEvent } from '../api/types';
import { EVENT_FIXED } from '../lib/labels';
import AppIcon from '../ui/AppIcon.vue';

const props = defineProps<{ event: PlannedEvent; calendar?: Calendar }>();

// An event of a Mac can lead to any page.
const place = computed(() => (/^https:\/\/(www|calendar)\.google\.com\//.test(props.event.link ?? '') ? 'Open in Google Calendar' : 'Open its page'));
</script>

<template>
  <div v-if="event.fixed || event.link || calendar?.only_read" class="event-elsewhere">
    <p v-if="event.fixed">{{ EVENT_FIXED[event.fixed] }}</p>
    <p v-else-if="calendar?.only_read">This calendar is only read. <RouterLink class="link" to="/settings?tab=calendars">Allow changes…</RouterLink></p>
    <a v-if="event.link" class="btn ghost" :href="event.link" target="_blank" rel="noopener noreferrer">{{ place }} <AppIcon name="external" :size="14" /></a>
  </div>
</template>

<style scoped>
.event-elsewhere {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.event-elsewhere > p {
  margin: 0;
}
</style>
