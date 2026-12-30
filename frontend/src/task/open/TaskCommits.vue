<script setup lang="ts">
// The commits that the task has made, each with its changes.
import { computed } from 'vue';
import type { Task } from '../../api/types';
import { ago, dateTime } from '../../lib/format';
import { basename } from '../../lib/paths';
import { useNow } from '../../lib/useNow';
import AppIcon from '../../ui/AppIcon.vue';
import LoadState from '../../ui/LoadState.vue';
import { useResource } from '../../ui/resource';
import { parseDiff } from './diff';
import DiffFileView from './DiffFileView.vue';
import OpenSection from './OpenSection.vue';
import { call } from '../../stores/call';

const props = defineProps<{ task: Task }>();
const now = useNow();
const commits = useResource(
  (signal) => call('GET /tasks/{id}/commits', { id: props.task.id, signal }),
  { reloadOn: [() => props.task.updated_at] },
);
const several = computed(() => new Set(commits.data.value?.map((c) => c.repository)).size > 1);
</script>

<template>
  <OpenSection v-if="commits.error.value || commits.data.value?.length" title="Commits" :note="commits.data.value?.length ? tn(commits.data.value.length, '{0} commit', '{0} commits') : ''">
    <LoadState :of="commits" :lines="2" failed="The commits could not be loaded.">
      <template #default="{ value }">
        <div>
          <details v-for="c in value" :key="c.repository + c.hash" class="commit">
            <summary>
              <span class="commit__hash">{{ c.hash.slice(0, 7) }}</span>
              <span class="commit__subject" :title="c.subject">{{ c.subject }}</span>
              <AppIcon name="chevron-right" :size="12" />
              <span v-if="several" class="commit__quiet" :title="c.repository">{{ basename(c.repository) }}</span>
              <time class="commit__quiet" :title="t('{0}, {1}', { as: 'author and date' }, c.author, dateTime(c.authored_at, now))">{{ ago(c.authored_at, now) }}</time>
            </summary>
            <div class="commit__files">
              <p v-if="c.patch_truncated" class="commit__quiet">Diff shortened because of its size.</p>
              <DiffFileView v-for="f in parseDiff(c.patch)" :key="f.path" :file="f" several />
            </div>
          </details>
        </div>
      </template>
    </LoadState>
  </OpenSection>
</template>

<style scoped>
.commit > summary {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: max(var(--h-control), var(--touch));
  margin-inline: -8px;
  padding: 0 8px;
  border-radius: var(--r-sm);
  list-style: none;
  cursor: pointer;
}
.commit > summary::-webkit-details-marker {
  display: none;
}
.commit > summary:hover {
  background: var(--bg-hover);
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
.commit__subject + svg + .commit__quiet {
  margin-left: auto;
}
.commit__files {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 2px 0 14px;
}
</style>
