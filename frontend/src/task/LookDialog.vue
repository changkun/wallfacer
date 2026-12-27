<script setup lang="ts">
// The changes that a person looks at before the work of a task lands. Accepting
// says which ones they were shown, and the server asks again for one that has
// become another in the meantime.
import { computed, ref } from 'vue';
import { api, ApiError } from '../api/client';
import type { Task, TaskDiff } from '../api/types';
import type { LookFile } from '../api/types.gen';
import { basename } from '../lib/paths';
import { orAnyway, type Excused } from '../rules/anyway';
import { inWorkspace } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import DiffFileView from './open/DiffFileView.vue';
import { fileKey, parseDiff } from './open/diff';

const props = defineProps<{ task: Task; files: LookFile[]; /** What they have said about it before: a commit message, or why a rule does not count. */ body?: Excused<{ message?: string }> }>();
const emit = defineEmits<{ close: [] }>();

const files = ref(props.files);
const diff = useResource((signal) => api<TaskDiff>('GET', inWorkspace(`/tasks/${props.task.id}/diff`), undefined, signal), { reloadOn: [() => props.task.updated_at] });
const changes = computed(() => {
  const all = parseDiff(diff.data.value?.diff ?? '');
  const several = new Set(all.map((f) => f.repository)).size > 1;
  return all.filter((f) => files.value.some((l) => (l.path === f.path || l.path === f.from) && (!several || basename(l.folder) === f.repository)));
});

const accepting = useAction(async () => {
  try {
    await orAnyway((body) => api('POST', inWorkspace(`/tasks/${props.task.id}/done`), body), { ...props.body, looked_at: files.value });
  } catch (e) {
    if (e instanceof ApiError && e.code === 'task_look_first') {
      const others = e.details.files as LookFile[];
      files.value = [...files.value.filter((f) => !others.some((o) => o.folder === f.folder && o.path === f.path)), ...others];
      await diff.reload();
      throw new Error('Some of it has changed meanwhile. Look at it again.');
    }
    throw e;
  }
}, { failed: 'The work was not accepted.', inline: true });
async function accept() {
  if (await accepting.run()) emit('close');
}
</script>

<template>
  <AppDialog open size="wide" title="Look at these changes first" description="In this workspace, a person looks at changes in these files before they land." @close="emit('close')">
    <LoadState :of="diff" failed="The changes could not be loaded.">
      <div class="look__files">
        <DiffFileView v-for="f in changes" :key="fileKey(f)" :file="f" />
      </div>
    </LoadState>
    <p v-if="accepting.error.value" class="look__error" role="alert">{{ accepting.error.value }}</p>
    <template #foot>
      <button type="button" class="btn ghost" @click="emit('close')">Not now</button>
      <button type="button" class="btn" :disabled="!changes.length || accepting.busy()" @click="accept">I have looked at them. Accept the work</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.look__files {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.look__error {
  margin: 10px 0 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
</style>
