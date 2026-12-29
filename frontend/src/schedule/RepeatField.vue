<script setup lang="ts">
// Whether an entry takes place once or on the same days of each week.
import { computed } from 'vue';
import { onDays } from '../lib/format';
import AppIcon from '../ui/AppIcon.vue';
import DaysField from '../ui/DaysField.vue';
import ValuePanel from '../ui/ValuePanel.vue';

const again = defineModel<boolean>('again', { required: true });
const days = defineModel<number[]>('days', { required: true });
/** The last day on which it takes place, or ''. */
const until = defineModel<string>('until', { required: true });
defineProps<{ /** The first day. Without one it has no last day either. */ from?: string }>();

const WAYS = [{ again: false, label: 'Once' }, { again: true, label: 'Daily' }];
const text = computed(() => (again.value ? onDays(days.value) : ''));
</script>

<template>
  <ValuePanel label="Repeat" icon="refresh" :text="text">
    <div class="repeat-field">
      <div class="repeat-field__ways" role="group" aria-label="Repeat">
        <button v-for="way in WAYS" :key="way.label" type="button" :aria-pressed="again === way.again" @click="again = way.again">
          {{ way.label }} <AppIcon v-if="again === way.again" name="check" :size="14" />
        </button>
      </div>
      <div v-if="again" class="repeat-field__times">
        <DaysField v-model="days" label="Days" />
        <label v-if="from !== undefined"><span>Until</span> <input v-model="until" type="date" class="field" :min="from"></label>
      </div>
    </div>
  </ValuePanel>
</template>

<style scoped>
.repeat-field {
  width: 252px;
}
.repeat-field__ways {
  display: flex;
  flex-direction: column;
  padding: 4px;
}
.repeat-field__ways > button {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: max(30px, var(--touch));
  padding: 0 8px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
}
.repeat-field__ways > button:hover {
  background: var(--bg-active);
}
.repeat-field__ways svg {
  color: var(--ink-3);
}
.repeat-field__times {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 10px 12px 12px;
  border-top: 1px solid var(--rule);
}
.repeat-field__times > label {
  display: flex;
  align-items: center;
  gap: 10px;
  color: var(--ink-2);
}
</style>
