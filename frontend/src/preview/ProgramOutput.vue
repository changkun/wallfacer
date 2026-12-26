<script setup lang="ts">
// What a program of a preview prints. The last lines say what it does now, so they stay
// in view until the person scrolls up.
import { nextTick, ref, watch } from 'vue';
import { inWorkspace } from '../stores/openWorkspace';
import CopyButton from '../ui/CopyButton.vue';
import { useOutput } from './output';

const props = defineProps<{ of: string; program: string; startedAt: string }>();
defineSlots<{ default(p: { text: string }): unknown }>();

const { text, error } = useOutput(
  () => inWorkspace(`/previews/${props.of}/output?${new URLSearchParams({ program: props.program })}`),
  () => props.startedAt,
);
const box = ref<HTMLElement | null>(null);
watch(text, async () => {
  const el = box.value;
  const atEnd = !el || el.scrollHeight - el.scrollTop - el.clientHeight < 24;
  await nextTick();
  if (atEnd && box.value) box.value.scrollTop = box.value.scrollHeight;
});
</script>

<template>
  <div class="output">
    <p v-if="error" class="output__error" role="alert">The output could not be loaded. {{ error }}</p>
    <pre ref="box" tabindex="0" :aria-label="`Output of ${program}`">{{ text || 'Nothing printed yet.' }}</pre>
    <div v-if="text" class="output__tools"><slot :text="text" /><CopyButton :text="text" label="Copy the output" /></div>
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
  background: var(--bg-sunk);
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
