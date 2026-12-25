<script setup lang="ts">
// Who said what, and when. A transcript can be added, also to one that is there.
import { computed, ref } from 'vue';
import { playTime } from '../lib/format';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { readTranscript, type Note } from './server';
import SoundPlayer from './SoundPlayer.vue';
import TranscriptDialog from './TranscriptDialog.vue';

const props = defineProps<{ note: Note }>();
const emit = defineEmits<{ change: [Note] }>();

const transcript = useResource((signal) => readTranscript(props.note.id, signal), { reloadOn: [() => props.note.transcript, () => props.note.sound?.heard] });
// The name stands once over what somebody says in one go.
const lines = computed(() => (transcript.data.value ?? []).map((line, i, all) => ({ ...line, goesOn: i > 0 && all[i - 1].speaker === line.speaker })));

const adding = ref(false);
function added(note: Note) {
  emit('change', note);
  void transcript.reload();
}
</script>

<template>
  <SoundPlayer v-if="note.sound?.state && note.sound.state !== 'recording'" :note="note" @change="emit('change', $event)" />
  <LoadState :of="transcript" failed="The transcript could not be loaded." :is-empty="(all) => !all.length">
    <template #default>
      <ol class="said">
        <li v-for="(line, i) in lines" :key="i" :class="{ 'said--on': line.goesOn }">
          <span class="said__at">{{ line.at === undefined ? '' : playTime(line.at) }}</span>
          <div><b v-if="line.speaker && !line.goesOn">{{ line.speaker }}</b><p>{{ line.text }}</p></div>
        </li>
      </ol>
    </template>
    <template #empty><p class="said__none">This note has no transcript.</p></template>
  </LoadState>
  <button v-if="note.write_up.state !== 'writing'" type="button" class="btn ghost said__add" @click="adding = true">{{ note.transcript ? 'Add another transcript' : 'Add a transcript' }}</button>
  <TranscriptDialog v-if="adding" :to="note.id" @close="adding = false" @done="added" />
</template>

<style scoped>
.said {
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: var(--fs-md);
  line-height: 1.55;
}
.said li {
  display: grid;
  grid-template-columns: 52px minmax(0, 1fr);
  margin-top: 12px;
}
.said li:first-child {
  margin-top: 0;
}
.said .said--on {
  margin-top: 2px;
}
.said__at {
  padding-top: 2px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.said b {
  font-weight: var(--fw-medium);
}
.said p {
  margin: 0;
  overflow-wrap: anywhere;
}
.said__none {
  margin: 0;
  color: var(--ink-3);
}
.said__add {
  margin-top: 16px;
}
</style>
