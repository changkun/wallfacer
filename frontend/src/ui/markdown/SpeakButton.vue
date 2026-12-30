<script setup lang="ts">
// Speaking in place of typing: a press begins, another one ends, and Escape in the field
// around it gives up.
import { computed } from 'vue';
import { playTime } from '../../lib/format';
import AppIcon from '../AppIcon.vue';
import { useDictation } from '../dictation';
import { t } from '../../i18n';

const emit = defineEmits<{ text: [string] }>();
const { state, seconds, press, drop } = useDictation((text) => emit('text', text));

const LABEL = { off: t('Dictate'), asking: t('Waiting for the microphone'), listening: t('Stop dictation'), writing: t('Transcribing…') };
const TITLE = { ...LABEL, listening: t('Stop (Esc cancels)') };
const label = computed(() => LABEL[state.value]);

defineExpose({
  /** From the press that begins until the words are there. */
  busy: computed(() => state.value !== 'off'),
  /** Whether it was listening, and does not any more. */
  giveUp: () => {
    if (state.value !== 'listening') return false;
    drop();
    return true;
  },
});
</script>

<template>
  <button
    type="button" class="icon-btn sm" :class="{ 'speak--on': state === 'listening' }" :aria-label="label" :title="TITLE[state]" :aria-pressed="state === 'listening'"
    :disabled="state === 'asking' || state === 'writing'" @mousedown.prevent @click="press"
  ><AppIcon :name="state === 'writing' ? 'spinner' : state === 'listening' ? 'stop' : 'microphone'" :size="15" /></button>
  <span v-if="state === 'listening'" class="speak__time">{{ playTime(seconds) }}</span>
</template>

<style scoped>
.speak--on,
.speak--on:hover {
  background: var(--tint-red);
  color: var(--err-ink);
}
.speak__time {
  color: var(--err-ink);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
</style>
