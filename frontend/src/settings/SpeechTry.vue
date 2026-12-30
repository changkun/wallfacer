<script setup lang="ts">
// Records some seconds and shows what was understood, before it matters.
import { computed, ref } from 'vue';
import type { SpeechProblem } from '../api/types.gen';
import { t } from '../i18n';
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
  if (state.value === 'listening') return t('Recording… Stops after {0} seconds.', LONGEST);
  if (state.value === 'writing') return t('Transcribing…');
  if (props.problem) return SPEECH_PROBLEM[props.problem];
  if (!store.listen) return t('No microphone access. Allow it in your browser settings.');
  return heard.value && `“${heard.value}”`;
});
const LABEL = { off: t('Record'), asking: t('Record'), listening: t('Stop'), writing: t('Record') };
function begin() {
  if (state.value === 'off') heard.value = '';
  press();
}
</script>

<template>
  <SettingsCard title="Test" bare>
    <div class="row">
      <span class="row-main">
        <span class="row-title">Test</span>
        <span class="row-help try__says" :class="{ 'try__says--problem': problem }" role="status">{{ says }}</span>
      </span>
      <span class="row-end">
        <span v-if="state === 'listening'" class="try__time">{{ playTime(seconds) }}</span>
        <button type="button" class="btn sm" :disabled="!!problem || !store.listen || state === 'asking' || state === 'writing'" @click="begin">{{ LABEL[state] }}</button>
      </span>
    </div>
  </SettingsCard>
</template>

<style scoped>
.try__says {
  overflow-wrap: anywhere;
}
.try__says:empty {
  display: none;
}
.try__says--problem {
  color: var(--err-ink);
}
.try__time {
  color: var(--err-ink);
  font-variant-numeric: tabular-nums;
}
</style>
