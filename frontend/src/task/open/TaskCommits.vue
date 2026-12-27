<script setup lang="ts">
// The commits that the task has made, each with its changes.
import { computed } from 'vue';
import { api } from '../../api/client';
import type { Task, TaskCommit } from '../../api/types';
import { ago, dateTime, plural } from '../../lib/format';
import { basename } from '../../lib/paths';
import { useNow } from '../../lib/useNow';
import AppIcon from '../../ui/AppIcon.vue';
import LoadState from '../../ui/LoadState.vue';
import { useResource } from '../../ui/resource';
import { parseDiff } from './diff';
import DiffFileView from './DiffFileView.vue';
import OpenSection from './OpenSection.vue';
import { inWorkspace } from '../../stores/openWorkspace';

const props = defineProps<{ task: Task }>();
const now = useNow();
const commits = useResource(
  async (signal) => (await api<TaskCommit[] | null>('GET', inWorkspace(`/tasks/${props.task.id}/commits`), undefined, signal)) ?? [],
  { reloadOn: [() => props.task.updated_at] },
);
const several = computed(() => new Set(commits.data.value?.map((c) => c.repository)).size > 1);
</script>

<template>
  <OpenSection v-if="commits.error.value || commits.data.value?.length" title="Commits" :note="commits.data.value?.length ? plural(commits.data.value.length, 'commit') : ''">
    <LoadState :of="commits" :lines="2" failed="The commits could not be loaded.">
      <template #default="{ value }">
        <div class="card">
          <details v-for="c in value" :key="c.repository + c.hash" class="commit">
            <summary>
              <AppIcon name="chevron-right" :size="12" />
              <span class="commit__hash">{{ c.hash.slice(0, 7) }}</span>
              <span class="commit__subject" :title="c.subject">{{ c.subject }}</span>
              <span v-if="several" class="commit__quiet" :title="c.repository">{{ basename(c.repository) }}</span>
              <time class="commit__quiet" :title="`${c.author}, ${dateTime(c.authored_at, now)}`">{{ ago(c.authored_at, now) }}</time>
            </summary>
            <div class="commit__files">
              <p v-if="c.patch_truncated" class="commit__quiet">The changes are too long to be shown whole.</p>
              <DiffFileView v-for="f in parseDiff(c.patch)" :key="f.path" :file="f" />
            </div>
          </details>
        </div>
      </template>
    </LoadState>
  </OpenSection>
</template>

<style scoped>
.commit + .commit {
  border-top: 1px solid var(--rule);
}
.commit > summary {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 14px;
  list-style: none;
  cursor: pointer;
}
.commit > summary::-webkit-details-marker {
  display: none;
}
.commit > summary > svg {
  flex: none;
  color: var(--ink-4);
}
.commit[open] > summary > svg {
  rotate: 90deg;
}
.commit__hash {
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  color: var(--ink-3);
}
.commit__subject {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.commit__quiet {
  flex: none;
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.commit__files {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 2px 14px 14px;
}
</style>
