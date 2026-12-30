<script setup lang="ts">
// Says in the bar of every page that this window records, leads to the note, and ends it. On the
// page of the note there is nowhere to lead to, and its name is there already.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import { playTime } from '../lib/format';
import { noteLink } from '../lib/links';
import { useRecorder } from '../recording/recorder';
import { useOpenPage } from '../stores/openPage';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import { t } from '../i18n';

const recorder = useRecorder();
const workspaces = useWorkspacesStore();
const opening = useAction(useOpenPage(), { failed: t('The page was not opened.') });
const route = useRoute();
const isHere = computed(() => !!recorder.note && workspaces.isActive(recorder.note.workspace) && route.path === noteLink(recorder.note.id).path);
const name = computed(() => {
  const { note } = recorder;
  if (!note) return '';
  return workspaces.isActive(note.workspace) ? note.title : `${note.title}, ${workspaces.nameOf(note.workspace)}`;
});
</script>

<template>
  <section v-if="recorder.note" class="recording" aria-label="Recording">
    <span v-if="isHere" class="recording__note recording__here"><span class="recording__dot" aria-hidden="true" /><span class="recording__time">{{ playTime(recorder.seconds) }}</span></span>
    <button v-else type="button" class="btn quiet recording__note" :aria-label="name" :title="t('Open “{0}”', name)" @click="opening.run(noteLink(recorder.note.id).path, recorder.note.workspace)">
      <span class="recording__dot" aria-hidden="true" /><span class="recording__time">{{ playTime(recorder.seconds) }}</span><span class="recording__name topbar__word">{{ name }}</span>
    </button>
    <button type="button" class="btn quiet lead" :disabled="recorder.state === 'ending'" @click="recorder.stop()">{{ recorder.state === 'ending' ? t('Saving…') : t('Stop') }}</button>
  </section>
</template>

<style scoped>
.recording {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  margin-right: 4px;
}
.recording__note {
  min-width: 0;
  color: var(--ink);
}
.recording__here {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 0 8px;
  font-size: var(--fs-sm);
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
  font-variant-numeric: tabular-nums;
}
.recording__name {
  max-width: 180px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
