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
  if (state.value === 'listening') return `Say something. It ends after ${LONGEST} seconds, or when you press Stop.`;
  if (state.value === 'writing') return 'Writing down what you said…';
  if (props.problem) return `${SPEECH_PROBLEM[props.problem]} Until that is changed, recordings are kept as they are.`;
  if (!store.listen) return 'This browser gives no microphone to this page.';
  return heard.value ? `“${heard.value}”` : 'Say a sentence and see what is understood. Nothing of it is kept.';
});
const LABEL = { off: 'Try it', asking: 'Try it', listening: 'Stop', writing: 'Try it' };
function begin() {
  if (state.value === 'off') heard.value = '';
  press();
}
</script>

<template>
  <SettingsCard title="Does it work?">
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
