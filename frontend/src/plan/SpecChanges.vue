<script setup lang="ts">
// How the code of a spec has changed since the spec was last updated.
import { computed } from 'vue';
import { date } from '../lib/format';
import { fileLink } from '../lib/links';
import { pathIn } from '../lib/paths';
import { call } from '../stores/call';
import type { Spec } from '../stores/specs';
import { fileKey, parseDiff } from '../task/open/diff';
import DiffFileView from '../task/open/DiffFileView.vue';
import AppDialog from '../ui/AppDialog.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';

const props = defineProps<{ spec: Spec }>();
const emit = defineEmits<{ close: [] }>();

const { workspace, path } = props.spec;
const changes = useResource((signal) => call('GET /specs/changes', { query: { workspace, path }, signal }));
const files = computed(() => parseDiff(changes.data.value?.patch ?? ''));
</script>

<template>
  <AppDialog open size="wide" title="Changes" :description="t('Since {0}', date(`${spec.spec.updated.slice(0, 10)}T12:00:00`))" @close="emit('close')">
    <LoadState :of="changes" failed="The changes could not be loaded.">
      <div class="spec-changes">
        <DiffFileView v-for="file in files" :key="fileKey(file)" :file="file" :whole="file.change === 'deleted' ? undefined : fileLink(pathIn(workspace, file.path))" />
        <p v-if="!files.length">The files are as they were.</p>
        <p v-else-if="changes.data.value?.cut">The rest is too large to show.</p>
      </div>
    </LoadState>
  </AppDialog>
</template>

<style scoped>
.spec-changes {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.spec-changes > p {
  margin: 0;
  color: var(--ink-3);
}
</style>
