<script setup lang="ts">
// Commits the person's own changes that keep the work from being merged, and merges it.
import { computed } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { UncommittedFiles } from '../../api/types.gen';
import { basename } from '../../lib/paths';
import { useTaskActions } from '../actions';

const props = defineProps<{ task: TaskRecord; uncommitted: UncommittedFiles[] }>();
const { run, busy } = useTaskActions();

const several = computed(() => props.uncommitted.length > 1);
const files = computed(() => props.uncommitted.flatMap(({ folder, files }) => files.map((file) => (several.value ? `${basename(folder)}/${file}` : file))));
/** The sentence above names the first ones. Nothing is committed that is not named. */
const listed = computed(() => props.uncommitted.some((of) => of.files.some((file) => !props.task.landing?.stop?.text.includes(file))));
</script>

<template>
  <div class="changes">
    <ul v-if="listed" aria-label="Files to commit">
      <li v-for="file in files" :key="file">{{ file }}</li>
    </ul>
    <button type="button" class="btn quiet merges" title="Commit and merge" :disabled="busy(task)" @click="run(task, 'done', { commit_changes: true })">Commit</button>
  </div>
</template>

<style scoped>
.changes {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  margin-top: 4px;
}
.changes ul {
  max-height: 160px;
  margin: 0;
  padding: 0;
  overflow: auto;
  color: var(--ink-2);
  font: var(--fs-sm) / 1.6 var(--font-sans);
  list-style: none;
  overflow-wrap: anywhere;
}
</style>
