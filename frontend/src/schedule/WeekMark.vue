<script setup lang="ts">
// What begins by itself at one time of a day: a run of a routine, or a task. It has no length,
// so it is a mark at the edge of the day, and its name is the tooltip. Several at the same
// time are one mark with a menu.
import { computed } from 'vue';
import { time } from '../lib/format';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import type { IconName } from '../ui/icons';
import type { Entry } from './entries';

const props = defineProps<{ entries: Entry[]; over?: boolean }>();
const emit = defineEmits<{ open: [Entry, HTMLElement] }>();
const icon = (e: Entry): IconName => (e.task?.kind === 'routine' ? 'routines' : 'play');
const label = (e: Entry) => (e.allDay ? e.title : `${time(e.start)} ${e.title}`);
const items = computed<MenuItem[]>(() => props.entries.map((e) => ({ id: e.key, label: label(e), icon: icon(e) })));
const choose = (key: string) => emit('open', props.entries.find((e) => e.key === key)!, document.body);
</script>

<template>
  <span class="week-mark" :class="{ over }" :title="entries.map(label).join('\n')">
    <button v-if="entries.length === 1" type="button" class="reach week-mark__button" :aria-label="label(entries[0])" @click="emit('open', entries[0], $event.currentTarget as HTMLElement)">
      <AppIcon :name="icon(entries[0])" :size="13" />
    </button>
    <AppMenu v-else :items="items" :label="`${entries.length} runs`" icon="routines" button-class="reach week-mark__button" @select="choose" />
  </span>
</template>

<style scoped>
.week-mark {
  display: block;
  width: 20px;
  height: 20px;
}
.week-mark :deep(.week-mark__button) {
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  border-radius: var(--r-xs);
  color: var(--ink-2);
}
.week-mark :deep(.week-mark__button:hover) {
  background: var(--bg-hover);
  color: var(--ink);
}
.week-mark.over :deep(.week-mark__button) {
  color: var(--ink-4);
}
.week-mark :deep(svg) {
  width: 13px;
  height: 13px;
}
</style>
