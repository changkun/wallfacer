<script setup lang="ts">
// The changes that a person looks at before the work of a task lands. Accepting
// says which ones they were shown, and the server asks again for one that has
// become another in the meantime.
import { computed, ref } from 'vue';
import { ApiError } from '../api/client';
import type { Task } from '../api/types';
import type { LookFile } from '../api/types.gen';
import { t } from '../i18n';
import { basename } from '../lib/paths';
import { orAnyway, type Excused } from '../rules/anyway';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { ACCEPT, useTaskActions } from './actions';
import DiffFileView from './open/DiffFileView.vue';
import { fileKey, parseDiff } from './open/diff';

const props = defineProps<{ task: Task; files: LookFile[]; /** What they have said about it before: a commit message, or why a rule does not count. */ body?: Excused<{ message?: string; pull_request?: boolean }> }>();
const emit = defineEmits<{ close: [] }>();

const files = ref(props.files);
const diff = useResource((signal) => call('GET /tasks/{id}/diff', { id: props.task.id, signal }), { reloadOn: [() => props.task.updated_at] });
const changes = computed(() => {
  const all = parseDiff(diff.data.value?.diff ?? '');
  const several = new Set(all.map((f) => f.repository)).size > 1;
  return all.filter((f) => files.value.some((l) => (l.path === f.path || l.path === f.from) && (!several || basename(l.folder) === f.repository)));
});

const accepting = useAction(async () => {
  try {
    await orAnyway((body) => call('POST /tasks/{id}/done', { id: props.task.id, body }), { ...props.body, looked_at: files.value });
  } catch (e) {
    if (e instanceof ApiError && e.code === 'task_look_first') {
      const others = e.details.files as LookFile[];
      files.value = [...files.value.filter((f) => !others.some((o) => o.folder === f.folder && o.path === f.path)), ...others];
      await diff.reload();
      throw new Error(t('The changes were updated. Review them again.'));
    }
    throw e;
  }
}, { failed: t('The work was not merged.'), inline: true });
const { named } = useTaskActions();
const name = computed(() => (props.body?.pull_request ? ACCEPT.pull : named(props.task, 'done')).label);
async function accept() {
  if (await accepting.run()) emit('close');
}
</script>

<template>
  <AppDialog open size="wide" title="Review changes" @close="emit('close')">
    <LoadState :of="diff" failed="The changes could not be loaded.">
      <div class="look__files">
        <DiffFileView v-for="f in changes" :key="fileKey(f)" :file="f" :several="changes.length > 1" />
      </div>
    </LoadState>
    <p v-if="accepting.error.value" class="look__error" role="alert">{{ accepting.error.value }}</p>
    <template #foot>
      <button type="button" class="btn merges" :disabled="!changes.length || accepting.busy()" @click="accept">{{ name }}</button>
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
