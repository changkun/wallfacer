<script setup lang="ts">
// Records some seconds and shows what was understood, before it matters.
import { computed, ref } from 'vue';
import type { SpeechProblem } from '../api/types.gen';
import { playTime } from '../lib/format';
import { SPEECH_PROBLEM } from '../lib/labels';
import { useDictation, useDictationStore } from '../ui/dictation';
import SettingsCard from '../ui/SettingsCard.vue';

const LONGEST = 10;
const props = defineProps<{ problem?: SpeechProblem }>();
const store = useDictationStore();
const heard = ref('');
const { state, seconds, press } = useDictation((text) => { heard.value = text; }, LONGEST);

const says = computed(() => {
  if (state.value === 'listening') return `Recording… Stops after ${LONGEST} seconds.`;
  if (state.value === 'writing') return 'Transcribing…';
  if (props.problem) return `${SPEECH_PROBLEM[props.problem]} Recordings are kept until then.`;
  if (!store.listen) return 'No microphone access. Allow it in your browser settings.';
  return heard.value ? `“${heard.value}”` : 'Record a sentence to test the transcription. It is not saved.';
});
const LABEL = { off: 'Record', asking: 'Record', listening: 'Stop', writing: 'Record' };
function begin() {
  if (state.value === 'off') heard.value = '';
  press();
}
</script>

<template>
  <SettingsCard title="Test">
    <div class="row">
      <span class="row-main"><span class="try__says" :class="{ 'try__says--problem': problem }" role="status">{{ says }}</span></span>
      <span class="row-end">
        <span v-if="state === 'listening'" class="try__time">{{ playTime(seconds) }}</span>
        <button type="button" class="btn sm" :disabled="!!problem || !store.listen || state === 'asking' || state === 'writing'" @click="begin">{{ LABEL[state] }}</button>
      </span>
    </div>
  </SettingsCard>
</template>

<style scoped>
.try__says {
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.try__says--problem {
  color: var(--err-ink);
}
.try__time {
  color: var(--err-ink);
  font-variant-numeric: tabular-nums;
}
</style>
