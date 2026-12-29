<script setup lang="ts">
// The end of the log of a failed check. The last lines have the error, so it
// opens there.
import { nextTick, ref, watch } from 'vue';
import { call } from '../stores/call';
import CopyButton from '../ui/CopyButton.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';

const props = defineProps<{ folder: string; job: number }>();
const log = useResource(
  (signal) => call('GET /shipping/checks/{job}/log', { job: props.job, query: { folder: props.folder }, signal }),
  { forgetOn: [() => props.job] },
);

const text = ref<HTMLElement | null>(null);
watch(log.data, async () => {
  await nextTick();
  if (text.value) text.value.scrollTop = text.value.scrollHeight;
});
</script>

<template>
  <LoadState :of="log" :lines="3" failed="The log could not be loaded." :is-empty="(got) => !got.log">
    <template #default="{ value }">
      <div class="check-log">
        <pre ref="text" tabindex="0" aria-label="End of the log">{{ value.log }}</pre>
        <CopyButton class="check-log__copy" :text="value.log" label="Copy log" />
      </div>
    </template>
    <template #empty><p class="check-log__none">GitHub has no log for this check.</p></template>
  </LoadState>
</template>

<style scoped>
.check-log {
  position: relative;
  margin: 2px 0 8px;
}
.check-log pre {
  max-height: 260px;
  margin: 0;
  padding: 10px 12px;
  overflow: auto;
  border-radius: var(--r-sm);
  background: var(--tint-neutral);
  color: var(--ink-2);
  font: var(--fs-sm) / 1.55 var(--font-mono);
  overscroll-behavior: contain;
}
.check-log__copy {
  position: absolute;
  top: 6px;
  right: 6px;
}
.check-log__none {
  margin: 0 0 6px;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
</style>
