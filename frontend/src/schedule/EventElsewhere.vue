<script setup lang="ts">
// The way to an event in its own calendar, with why it cannot be changed here.
import { computed } from 'vue';
import type { Calendar, PlannedEvent } from '../api/types';
import { t } from '../i18n';
import { EVENT_FIXED } from '../lib/labels';
import AppIcon from '../ui/AppIcon.vue';

const props = defineProps<{ event: PlannedEvent; calendar?: Calendar }>();

// An event of a Mac can lead to any page.
const place = computed(() => (/^https:\/\/(www|calendar)\.google\.com\//.test(props.event.link ?? '') ? 'Google Calendar' : ''));
</script>

<template>
  <div v-if="event.fixed || event.link || calendar?.only_read" class="event-elsewhere">
    <p v-if="event.fixed">{{ EVENT_FIXED[event.fixed] }}</p>
    <p v-else-if="calendar?.only_read">Read-only calendar. <RouterLink class="link" to="/settings?tab=calendars">Settings</RouterLink></p>
    <a v-if="event.link" class="btn quiet lead" :href="event.link" :aria-label="place ? t('Open in {0}', place) : undefined" target="_blank" rel="noopener noreferrer">{{ place || t('Open link') }} <AppIcon name="external" :size="13" /></a>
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
