<script setup lang="ts">
// Says on every page what is wrong with the recording of this window.
import { useRecorder } from '../recording/recorder';

const recorder = useRecorder();
</script>

<template>
  <p v-if="recorder.note" class="recording-warning" role="status">{{ recorder.warning }}</p>
</template>

<style scoped>
.recording-warning {
  margin: 0;
  padding: 7px 16px;
  border-bottom: 1px solid var(--rule);
  background: var(--bg);
  color: var(--warn-ink);
  line-height: 1.45;
}
.recording-warning:empty {
  display: none;
}
</style>
