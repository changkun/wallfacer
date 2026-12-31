<script setup lang="ts">
// What else is known of a spec: what its header has, where its file is, and the task that does
// the work.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { TaskRecord } from '../api/types';
import { t } from '../i18n';
import PullLink from '../landing/PullLink.vue';
import { currentPulls } from '../landing/pulls';
import { date } from '../lib/format';
import { labelOf } from '../lib/labels';
import { taskLink } from '../lib/links';
import ProjectOf from '../projects/ProjectOf.vue';
import { specsOf, useProjectsStore } from '../projects/projects';
import { useShippingStore } from '../shipping/state';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore, type Spec } from '../stores/specs';
import { taskName } from '../task/dependencies';
import AppIcon from '../ui/AppIcon.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import SpecFile from './SpecFile.vue';
import { isOutside, shortened } from './specPath';
import { EFFORT, nameOf, statusOf } from './specStatus';
import { useSpecLink } from './useSpecLink';
import { stateOf } from '../task/state';

const props = defineProps<{
  spec: Spec;
  /** Null when there is none any more, undefined while that is not known. */
  task: TaskRecord | null | undefined;
}>();

const specs = useSpecStore();
const link = useSpecLink();
const projects = useProjectsStore();

/** The folder it is in, where the workspace has several. */
const folder = computed(() => useOpenWorkspaceStore().folderName(props.spec.workspace));
const header = computed(() => props.spec.spec);
const markOf = (spec: Spec) => { const { glyph, share, label } = statusOf(spec); return { glyph, share, label }; };
const dependencies = computed(() => header.value.depends_on.map((path) => ({
  path, outside: isOutside(path), spec: isOutside(path) ? undefined : specs.find(path, props.spec.workspace) ?? specs.find(path),
})));
// A date without a time is the same day everywhere.
const day = (value: string) => date(`${value.slice(0, 10)}T12:00:00`);
const written = computed(() => {
  const { author, created, updated } = header.value;
  const first = author && created ? t('by {0} on {1}', author, day(created)) : author ? t('by {0}', author) : created ? t('on {0}', day(created)) : '';
  if (!updated || updated === created) return first;
  return first ? t('{0}, changed on {1}', first, day(updated)) : t('changed on {0}', day(updated));
});

const linked = computed(() => header.value.dispatched_task_id ?? '');
const shipping = useShippingStore();
const pull = computed(() => shipping.pullOf(linked.value)?.pull);
/** Those that Shipping does not name, because they are merged. */
const others = computed(() => (props.task && !pull.value ? currentPulls(props.task) : []));
</script>

<template>
  <dl class="facts">
    <dt>File</dt>
    <dd><SpecFile :path="spec.path" :folder="spec.workspace" :archived="header.status === 'archived'" /></dd>
    <template v-if="folder">
      <dt>Folder</dt>
      <dd :title="spec.workspace">{{ folder }}</dd>
    </template>
    <template v-if="!header.doc">
      <dt>Type</dt>
      <dd>{{ spec.is_leaf ? t('Implementation') : t('Design') }}</dd>
      <template v-if="header.effort">
        <dt>Effort</dt>
        <dd>{{ labelOf(EFFORT, header.effort) }}</dd>
      </template>
      <template v-if="projects.several">
        <dt>Project</dt>
        <dd><ProjectOf :project="spec.project" :work="specsOf(spec)" @moved="specs.fetchTree()" /></dd>
      </template>
      <template v-if="task">
        <dt>Task</dt>
        <dd><span class="facts__link"><StateGlyph :glyph="stateOf(task).glyph" :label="stateOf(task).label" :size="14" /> <RouterLink class="link" :to="taskLink(task.id)">{{ taskName(task) }}</RouterLink></span></dd>
      </template>
      <template v-if="pull">
        <dt>Pull request</dt>
        <dd><a class="link" :href="pull.url" target="_blank" rel="noopener noreferrer">#{{ pull.number }} {{ pull.title }}{{ pull.draft ? ', a draft' : '' }} <AppIcon name="external" :size="11" /></a></dd>
      </template>
      <template v-else-if="others.length">
        <dt>{{ others.length === 1 ? t('Pull request') : t('Pull requests') }}</dt>
        <dd><span class="facts__link"><PullLink v-for="one in others" :key="one.id" :pull="one" /></span></dd>
      </template>
      <template v-if="dependencies.length">
        <dt>Depends on</dt>
        <dd>
          <span v-for="d in dependencies" :key="d.path" class="facts__link" :title="d.path">
            <template v-if="d.spec"><StateGlyph v-bind="markOf(d.spec)" :size="14" /> <RouterLink class="link" :to="link(d.path, d.spec.workspace)">{{ nameOf(d.spec) }}</RouterLink></template>
            <template v-else>{{ shortened(d.path) }} <span class="facts__note">{{ d.outside ? t('In another folder') : t('Not found') }}</span></template>
          </span>
        </dd>
      </template>
      <template v-if="header.affects.length">
        <dt>Affects</dt>
        <dd><span v-for="path in header.affects" :key="path" :title="path">{{ shortened(path) }}</span></dd>
      </template>
      <template v-if="written">
        <dt>Written</dt>
        <dd>{{ written }}</dd>
      </template>
    </template>
  </dl>
</template>

<style scoped>
/* All rows have one height, and a line that wraps goes on below it. */
.facts {
  --row: max(26px, var(--touch));
  --above: calc((var(--row) - 20px) / 2);
  display: grid;
  grid-template-columns: 96px minmax(0, 1fr);
  gap: 0 12px;
  margin: 0;
  font-size: var(--fs-base);
  line-height: 20px;
  color: var(--ink-2);
}
dt {
  padding: var(--above) 0;
  color: var(--ink-3);
}
dd {
  display: flex;
  flex-wrap: wrap;
  gap: 0 14px;
  min-width: 0;
  margin: 0;
}
dd:not(:has(.link)) {
  padding: var(--above) 0;
}
dd:has(.link) > * {
  min-height: var(--row);
}
.facts__link {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.link {
  padding: var(--above) 0;
}
.facts__note {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
@media (max-width: 860px) {
  .facts {
    grid-template-columns: 82px minmax(0, 1fr);
  }
}
</style>
