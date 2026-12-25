<script setup lang="ts">
// What the header of a spec says about it, with the task that does the work.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { SpecStaleCandidate, TaskPulls, TaskRecord } from '../api/types';
import { api } from '../api/client';
import { date } from '../lib/format';
import { labelOf, TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { folderNames } from '../lib/paths';
import { inWorkspace } from '../stores/openWorkspace';
import { useSpecStore, type Spec } from '../stores/specs';
import { taskName } from '../task/dependencies';
import AppIcon from '../ui/AppIcon.vue';
import CopyButton from '../ui/CopyButton.vue';
import { useResource } from '../ui/resource';
import { isOutside, shortened } from './specPath';
import { EFFORT, nameOf, statusOf } from './specStatus';
import { useSpecLink } from './useSpecLink';

const props = defineProps<{
  spec: Spec;
  /** Null when it was deleted, undefined while that is not known. */
  task: TaskRecord | null | undefined;
  stale?: SpecStaleCandidate;
}>();

const specs = useSpecStore();
const link = useSpecLink();

/** The folder it is in, where there are several. */
const folder = computed(() => (specs.folders.length > 1 ? folderNames(specs.folders.map((f) => f.workspace)).get(props.spec.workspace) : ''));
const header = computed(() => props.spec.spec);
const status = computed(() => statusOf(props.spec));
const kind = computed(() => (props.spec.is_leaf ? 'Implementation' : 'Design'));
const dependencies = computed(() => (header.value.depends_on ?? []).map((path) => ({
  path, outside: isOutside(path), spec: isOutside(path) ? undefined : specs.find(path, props.spec.workspace),
})));
// A date without a time is the same day everywhere.
const day = (value: string) => date(`${value.slice(0, 10)}T12:00:00`);
const changed = computed(() => new Set(props.stale?.files ?? []));

const linked = computed(() => header.value.dispatched_task_id ?? '');
const branched = computed(() => (props.task?.branch_name ? `${props.task.id} ${props.task.status}` : ''));
const pull = useResource(
  // Without a branch there can be none. This answer also is no error where GitHub is not used.
  async (signal) => (branched.value ? (await api<TaskPulls>('GET', inWorkspace('/tasks/pulls'), undefined, signal)).pulls?.[linked.value] ?? null : null),
  { reloadOn: [branched] },
);
</script>

<template>
  <div class="facts">
    <p class="facts__line">
      <span class="pill" :class="`pill-${status.tone}`"><span class="pill-dot" />{{ status.label }}</span>
      <template v-if="!header.doc"><span>{{ kind }}</span><span v-if="header.effort">{{ labelOf(EFFORT, header.effort) }} effort</span></template>
      <span v-if="folder" :title="spec.workspace">{{ folder }}</span>
      <span class="facts__path"><span :title="spec.path">{{ shortened(spec.path, 60) }}</span><CopyButton :text="spec.path" label="Copy the path" /></span>
    </p>
    <dl v-if="!header.doc">
      <template v-if="linked">
        <dt>Task</dt>
        <dd>
          <template v-if="task"><RouterLink class="link" :to="taskLink(task.id)">{{ taskName(task) }}</RouterLink> <span class="facts__note">{{ TASK_STATUS[task.status].label }}</span></template>
          <span v-else class="facts__note">{{ task === null ? 'The linked task no longer exists.' : 'Loading…' }}</span>
          <slot name="task" />
        </dd>
      </template>
      <template v-if="pull.data.value">
        <dt>Pull request</dt>
        <dd><a class="link" :href="pull.data.value.html_url" target="_blank" rel="noopener noreferrer">#{{ pull.data.value.number }} {{ pull.data.value.title }}{{ pull.data.value.draft ? ', a draft' : '' }} <AppIcon name="external" :size="11" /></a></dd>
      </template>
      <template v-if="dependencies.length">
        <dt>Depends on</dt>
        <dd>
          <span v-for="d in dependencies" :key="d.path" class="facts__chip" :class="{ 'is-missing': !d.spec }" :title="d.path">
            <RouterLink v-if="d.spec" class="link" :to="link(d.path, spec.workspace)">{{ nameOf(d.spec) }}</RouterLink>
            <template v-else>{{ shortened(d.path) }}</template>
            <span class="facts__note">{{ d.spec ? statusOf(d.spec).label : d.outside ? 'In another folder' : 'Not found' }}</span>
          </span>
        </dd>
      </template>
      <template v-if="header.affects?.length">
        <dt>Affects</dt>
        <dd><span v-for="path in header.affects" :key="path" class="facts__chip" :title="path"><span>{{ shortened(path) }}</span><span v-if="changed.has(path)" class="facts__changed">Changed since</span></span></dd>
      </template>
      <template v-if="header.author || header.created">
        <dt>Written</dt>
        <dd>
          <template v-if="header.author">by {{ header.author }}</template><template v-if="header.created"> on {{ day(header.created) }}</template><template v-if="header.updated && header.updated !== header.created">, changed on {{ day(header.updated) }}</template>
        </dd>
      </template>
    </dl>
  </div>
</template>

<style scoped>
.facts {
  font-size: var(--fs-base);
  color: var(--ink-2);
}
.facts__line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  margin: 0;
}
.facts__path {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  color: var(--ink-3);
  overflow-wrap: anywhere;
}
dl {
  display: grid;
  grid-template-columns: 96px minmax(0, 1fr);
  gap: 5px 12px;
  margin: 10px 0 0;
}
dt {
  color: var(--ink-3);
}
dd {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 14px;
  min-width: 0;
  margin: 0;
}
.facts__chip {
  display: inline-flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}
.facts__chip.is-missing {
  color: var(--ink-3);
}
.facts__note {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.facts__changed {
  font-size: var(--fs-sm);
  color: var(--warn-ink);
}
@media (max-width: 720px) {
  dl {
    grid-template-columns: 78px minmax(0, 1fr);
  }
}
</style>
