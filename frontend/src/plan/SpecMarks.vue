<script setup lang="ts">
// What stands at the end of the row of a spec, and what a person has chosen to see there. A mark
// that only some specs have keeps its place in the others, so that the rows can be read downwards.
import { computed } from 'vue';
import { dayNamedBy } from '../lib/days';
import { date, plural } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { useSpecStore, type Spec } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import AppIcon from '../ui/AppIcon.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { statusOf } from './specStatus';
import { isArchived } from './tree';
import type { Property } from './view';

const props = defineProps<{ spec: Spec; shown: readonly Property[] }>();
const specs = useSpecStore();
const tasks = useTaskStore();

const shows = (what: Property) => props.shown.includes(what);
/** Its status is no longer true, so this stands in its place, and is not left out. */
const outdated = computed(() => specs.isOutdated(props.spec));
const status = computed(() => statusOf(props.spec));
const progress = computed(() => (props.spec.is_leaf ? undefined : specs.progressOf(props.spec)));
const task = computed(() => {
  const id = props.spec.spec.dispatched_task_id;
  if (!id) return undefined;
  const known = tasks.find(id);
  if (!known) return { title: 'Task', tone: 'neutral' };
  const { label, tone } = TASK_STATUS[known.status];
  return { title: `Task: ${taskName(known)}, ${label.toLowerCase()}`, tone };
});
</script>

<template>
  <span class="marks">
    <span v-if="shows('progress') && progress?.Total" :title="`${progress.Complete} of ${plural(progress.Total, 'spec')} complete`">{{ progress.Complete }}/{{ progress.Total }}</span>
    <time v-if="shows('changed')">{{ date(dayNamedBy(spec.spec.updated)) }}</time>
    <span v-if="shows('task')" class="marks__one"><span v-if="task" class="marks__task" :class="`marks__task--${task.tone}`" role="img" :aria-label="task.title" :title="task.title"><AppIcon name="board" :size="12" /></span></span>
    <span v-if="outdated || shows('status')" class="marks__one">
      <AppIcon v-if="outdated" class="marks__outdated" name="warning" :size="14" role="img" aria-hidden="false" aria-label="Outdated" title="Outdated: its code has changed" />
      <AppIcon v-else-if="isArchived(spec)" name="archive" :size="12" role="img" aria-hidden="false" :aria-label="status.label" />
      <StateGlyph v-else :glyph="status.glyph" :share="status.share" :label="status.label" :size="14" />
    </span>
  </span>
</template>

<style scoped>
.marks {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.marks__one {
  display: inline-flex;
  justify-content: center;
  width: 14px;
}
.marks > time {
  min-width: 42px;
  text-align: right;
}
.marks__outdated {
  color: var(--warn);
}
.marks__task {
  display: inline-flex;
}
.marks__task--run {
  color: var(--run);
}
.marks__task--warn {
  color: var(--warn);
}
.marks__task--ok {
  color: var(--ok);
}
.marks__task--err {
  color: var(--err);
}
</style>
