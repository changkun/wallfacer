<script setup lang="ts">
// What a program prints. The last lines say what it does now, so they stay in view until the
// person scrolls up.
import { ref, watch } from 'vue';
import CopyButton from './CopyButton.vue';
import { useFollowedEnd } from './followedEnd';
import { useFollowedText } from './followedText';

const props = defineProps<{
  path: string;
  /** Another one when the program begins anew at the same path. */
  run: string;
  /** What has printed it. */
  of: string;
  ended: boolean;
}>();
defineSlots<{ default(p: { text: string }): unknown }>();

/** More than the server keeps of any program, so that only one that never ends loses its beginning. */
const KEPT = 1_100_000;
const { text, error } = useFollowedText(() => props.path, () => props.run, KEPT);
const box = ref<HTMLElement | null>(null);
const end = useFollowedEnd(() => box.value);
watch(text, end.toEnd, { flush: 'post' });
</script>

<template>
  <div class="output">
    <p v-if="error" class="output__error" role="alert">The output could not be loaded. {{ error }}</p>
    <pre ref="box" tabindex="0" :aria-label="t('Output of {0}', of)">{{ text || (ended ? t('No output.') : t('No output yet.')) }}</pre>
    <div v-if="text" class="output__tools"><slot :text="text" /><CopyButton :text="text" label="Copy output" /></div>
  </div>
</template>

<style scoped>
.output {
  position: relative;
}
.output pre {
  min-height: 60px;
  max-height: 300px;
  margin: 0;
  padding: 10px 12px;
  overflow: auto;
  border-radius: var(--r-lg);
  background: var(--tint-neutral);
  color: var(--ink-2);
  font: var(--fs-sm) / 1.55 var(--font-mono);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  overscroll-behavior: contain;
}
.output__tools {
  position: absolute;
  top: 6px;
  right: 6px;
  display: flex;
  gap: 4px;
}
.output__error {
  margin: 0 0 6px;
  color: var(--err-ink);
  font-size: var(--fs-base);
}
</style>
