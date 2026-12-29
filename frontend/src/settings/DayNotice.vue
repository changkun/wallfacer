<script setup lang="ts">
// Whether and when the person is told what their day has.
import { ref, watch } from 'vue';
import type { Morning } from '../api/types';
import AppIcon from '../ui/AppIcon.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import DaysField from '../ui/DaysField.vue';

const props = defineProps<{ day: Morning; busy: boolean }>();
const emit = defineEmits<{ change: [Morning] }>();

/** What it was last, or what it is when somebody switches it on for the first time. */
const last = ref<Morning>({ at: '08:30', days: [1, 2, 3, 4, 5] });
watch(() => props.day, (day) => { if (day.at) last.value = day; }, { immediate: true });
const change = (part: Partial<Morning>) => emit('change', { ...last.value, ...part });
</script>

<template>
  <div class="row">
    <AppIcon class="day-notice__icon" name="calendar" :size="16" />
    <span class="row-main"><span class="row-title" title="Daily summary">Daily</span></span>
    <AppSwitch class="row-end" :on="!!day.at" label="Daily summary" hide-label :busy="busy" @change="emit('change', $event ? last : { at: '' })" />
  </div>
  <div v-if="day.at" class="row day-notice">
    <!-- An empty time is one that is being typed. -->
    <input type="time" class="field" :value="day.at" aria-label="Time" @change="($event.target as HTMLInputElement).value && change({ at: ($event.target as HTMLInputElement).value })">
    <DaysField :model-value="day.days ?? []" label="Days" @update:model-value="change({ days: $event })" />
  </div>
</template>

<style scoped>
.day-notice__icon {
  flex: none;
  width: 20px;
  color: var(--ink-3);
}
.day-notice {
  flex-wrap: wrap;
  gap: 8px 14px;
  padding-left: calc(14px + 20px + var(--gap-row));
}
.day-notice > .field {
  width: 124px;
}
</style>
