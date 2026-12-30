<script setup lang="ts">
// When the work begins: from the backlog, at once, at a moment, or again and again as a routine.
// It is a word in the line of the button that adds the task, and each choice says what it does.
import { computed, nextTick, ref } from 'vue';
import type { Daily } from '../api/types';
import { t } from '../i18n';
import { addDays, dateField } from '../lib/days';
import { nearTime, time } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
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
  /** Another task has to be done first, so it cannot begin at once. */
  blocked?: boolean;
}>();

const NAMES: Record<Beginning, string> = { later: TASK_STATUS.backlog.label, now: t('Now', { as: 'start' }), at: t('Date'), repeat: t('Repeat') };
const DOES: Record<Beginning, string> = {
  later: t('Waits until it is started'), now: t('An agent starts at once'), at: t('Starts at a time you choose'), repeat: t('Again and again, as a routine'),
};
/** Whether it has a time, which is chosen below. */
const isTimed = (way: Beginning) => way === 'at' || way === 'repeat';
const text = computed(() => {
  if (!isTimed(begin.value)) return NAMES[begin.value];
  return (begin.value === 'at' ? nearTime(at.value) : timesInWords({ daily: daily.value, every: every.value })) || t('No time');
});
/** A moment ends with its time, in every language. */
const dayOf = (moment: string) => moment.slice(0, moment.length - time(at.value).length).replace(/,? $/, '');
/** The day without its time, and that it repeats without the days. */
const short = computed(() => (begin.value === 'at' ? dayOf(text.value) : begin.value === 'repeat' ? NAMES.repeat : undefined));

const open = ref(false);
const fields = ref<HTMLElement | null>(null);
async function choose(way: Beginning) {
  begin.value = way;
  if (!isTimed(way)) {
    open.value = false;
    return;
  }
  if (way === 'at' && !at.value) at.value = `${dateField(addDays(Date.now(), 1))}T09:00`;
  await nextTick();
  fields.value?.querySelector<HTMLElement>('button, input')?.focus();
}
</script>

<template>
  <ValuePanel v-model:open="open" label="Schedule" words :text="text" :short="short">
    <div class="schedule-field">
      <div v-if="ways.length > 1" class="schedule-field__ways" role="group" aria-label="Start">
        <button
          v-for="way in ways" :key="way" type="button" :aria-label="NAMES[way]" :aria-description="DOES[way]" :aria-pressed="begin === way"
          :disabled="way === 'now' && blocked" :title="way === 'now' && blocked ? t('Blocked') : undefined" @click="choose(way)"
        >
          <span class="schedule-field__way">{{ NAMES[way] }} <small>{{ DOES[way] }}</small></span>
          <AppIcon v-if="begin === way" name="check" :size="14" />
        </button>
      </div>
      <div v-if="isTimed(begin)" ref="fields" class="schedule-field__times">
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
  min-height: max(30px, var(--touch));
  padding: 5px 8px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  text-align: left;
}
.schedule-field__way {
  display: flex;
  flex-direction: column;
  line-height: 1.35;
}
.schedule-field__way > small {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.schedule-field__ways > button:hover {
  background: var(--bg-active);
}
.schedule-field__ways > button:disabled {
  background: none;
  color: var(--ink-3);
  cursor: default;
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
