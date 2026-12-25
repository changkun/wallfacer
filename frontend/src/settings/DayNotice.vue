<script setup lang="ts">
// Whether and when the person is told what their day has.
import { ref, watch } from 'vue';
import type { Morning } from '../api/types';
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
    <span class="row-main">
      <span class="row-title">Your day</span>
      <span class="row-help">What is on your schedule, what waits for you and what has landed, at a time that you choose.</span>
    </span>
    <AppSwitch class="row-end" :on="!!day.at" label="Your day" hide-label :busy="busy" @change="emit('change', $event ? last : { at: '' })" />
  </div>
  <div v-if="day.at" class="row day-notice">
    <!-- An empty time is one that is being typed. -->
    <input type="time" class="field" :value="day.at" aria-label="When you are told of your day" @change="($event.target as HTMLInputElement).value && change({ at: ($event.target as HTMLInputElement).value })">
    <DaysField :model-value="day.days ?? []" label="The days on which you are told" @update:model-value="change({ days: $event })" />
  </div>
</template>

<style scoped>
.day-notice {
  flex-wrap: wrap;
  gap: 8px 14px;
}
.day-notice > .field {
  width: 124px;
}
</style>
