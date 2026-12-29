<script setup lang="ts">
// When the work begins: by hand, at a moment, or again and again as a routine.
import { computed, nextTick, ref } from 'vue';
import type { Daily } from '../api/types';
import { addDays, dateField } from '../lib/days';
import { nearTime } from '../lib/format';
import RunTimes from '../routines/RunTimes.vue';
import { timesInWords } from '../routines/schedule';
import AppIcon from '../ui/AppIcon.vue';
import ValuePanel from '../ui/ValuePanel.vue';
import type { Beginning } from './taskForm';

const begin = defineModel<Beginning>('begin', { required: true });
const at = defineModel<string>('at', { required: true });
const daily = defineModel<Daily | null>('daily', { required: true });
const every = defineModel<number | null>('every', { required: true });
defineProps<{
  /** What there is to choose from. A routine always repeats. */
  ways: Beginning[];
}>();

const NAMES: Record<Beginning, string> = { manual: 'Manually', at: 'At a set time', repeat: 'Repeatedly' };
const text = computed(() => {
  if (begin.value === 'manual') return NAMES.manual;
  return (begin.value === 'at' ? nearTime(at.value) : timesInWords({ daily: daily.value, every: every.value })) || 'No time set';
});

const open = ref(false);
const fields = ref<HTMLElement | null>(null);
async function choose(way: Beginning) {
  begin.value = way;
  if (way === 'manual') {
    open.value = false;
    return;
  }
  if (way === 'at' && !at.value) at.value = `${dateField(addDays(Date.now(), 1))}T09:00`;
  await nextTick();
  fields.value?.querySelector<HTMLElement>('button, input')?.focus();
}
</script>

<template>
  <ValuePanel v-model:open="open" label="Schedule" icon="calendar" :text="text" :usual="begin === 'manual'">
    <div class="schedule-field">
      <div v-if="ways.length > 1" class="schedule-field__ways" role="group" aria-label="Start">
        <button v-for="way in ways" :key="way" type="button" :aria-pressed="begin === way" @click="choose(way)">
          {{ NAMES[way] }} <AppIcon v-if="begin === way" name="check" :size="14" />
        </button>
      </div>
      <div v-if="begin !== 'manual'" ref="fields" class="schedule-field__times">
        <input v-if="begin === 'at'" v-model="at" type="datetime-local" class="field" aria-label="Date and time">
        <RunTimes v-else v-model:daily="daily" v-model:every="every" />
      </div>
    </div>
  </ValuePanel>
</template>

<style scoped>
.schedule-field {
  width: 252px;
}
.schedule-field__ways {
  display: flex;
  flex-direction: column;
  padding: 4px;
}
.schedule-field__ways > button {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 30px;
  padding: 0 8px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
}
.schedule-field__ways > button:hover {
  background: var(--bg-active);
}
.schedule-field__ways svg {
  color: var(--ink-3);
}
.schedule-field__times {
  padding: 10px 12px 12px;
}
.schedule-field__ways + .schedule-field__times {
  border-top: 1px solid var(--rule);
}
</style>
