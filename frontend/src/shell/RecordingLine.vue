<script setup lang="ts">
// Says on every page that this window records, and what is wrong with it.
import { playTime } from '../lib/format';
import { noteLink } from '../lib/links';
import { useRecorder } from '../recording/recorder';
import { useOpenPage } from '../stores/openPage';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';

const recorder = useRecorder();
const workspaces = useWorkspacesStore();
const opening = useAction(useOpenPage(), { failed: 'The page was not opened.' });
</script>

<template>
  <section v-if="recorder.note" class="recording frost" aria-label="Recording">
    <span class="recording__dot" aria-hidden="true" />
    <span class="recording__time">{{ playTime(recorder.seconds) }}</span>
    <button type="button" class="link recording__note" @click="opening.run(noteLink(recorder.note.id).path, recorder.note.workspace)">
      {{ recorder.note.title }}<template v-if="!workspaces.isActive(recorder.note.workspace)">, {{ workspaces.nameOf(recorder.note.workspace) }}</template>
    </button>
    <button type="button" class="btn sm" :disabled="recorder.state === 'ending'" @click="recorder.stop()">{{ recorder.state === 'ending' ? 'Saving…' : 'Stop' }}</button>
    <p class="recording__warning" role="status">{{ recorder.warning }}</p>
  </section>
</template>

<style scoped>
.recording {
  --frost-on: color-mix(in srgb, var(--err) 10%, var(--bg));
  position: relative;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  padding: 5px 16px 5px 20px;
  border-bottom: 1px solid var(--rule);
}
.recording__dot {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--err);
  animation: pulse 1.6s ease-in-out infinite;
}
.recording__time {
  color: var(--err-ink);
  font-weight: var(--fw-medium);
  font-variant-numeric: tabular-nums;
}
.recording__note {
  display: block;
  flex: 1;
  min-width: 0;
  overflow: hidden;
  color: var(--ink);
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.recording__warning {
  flex-basis: 100%;
  margin: 0;
  color: var(--warn-ink);
  line-height: 1.45;
}
.recording__warning:empty {
  display: none;
}
</style>
