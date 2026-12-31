<script setup lang="ts">
// What stands at the end of the row or the card of a spec, see marks.ts. A mark that only some specs
// have keeps its place in the others, so that the rows can be read downwards.
import { computed } from 'vue';
import { t } from '../i18n';
import { dayNamedBy } from '../lib/days';
import { date } from '../lib/format';
import { useSpecStore, type Spec } from '../stores/specs';
import { taskName } from '../task/dependencies';
import AppIcon from '../ui/AppIcon.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { useTaskOf } from './marks';
import { statusOf } from './specStatus';
import { isArchived } from './tree';
import type { Property } from './view';
import { stateOf } from '../task/state';

const props = defineProps<{ spec: Spec; shown: readonly Property[] }>();
const specs = useSpecStore();
const taskOf = useTaskOf();

const shows = (what: Property) => props.shown.includes(what);
const status = computed(() => statusOf(props.spec));
const progress = computed(() => (props.spec.is_leaf ? undefined : specs.progressOf(props.spec)));
const task = computed(() => {
  const found = taskOf(props.spec);
  if (!found) return undefined;
  const { label, tone } = stateOf(found);
  return { title: t('Task: {0}, {1}', taskName(found), label.toLowerCase()), tone };
});
</script>

<template>
  <span class="marks">
    <span v-if="shows('progress') && progress?.Total" :title="tn(progress.Total, '{1} of {0} spec complete', '{1} of {0} specs complete', progress.Complete)">{{ progress.Complete }}/{{ progress.Total }}</span>
    <time v-if="shows('changed')">{{ date(dayNamedBy(spec.spec.updated)) }}</time>
    <span v-if="shows('task')" class="marks__one"><span v-if="task" class="marks__task" :class="`marks__task--${task.tone}`" role="img" :aria-label="task.title" :title="task.title"><AppIcon name="board" :size="12" /></span></span>
    <span v-if="shows('status')" class="marks__one">
      <AppIcon v-if="isArchived(spec)" name="archive" :size="12" role="img" aria-hidden="false" :aria-label="status.label" />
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
.marks__task {
  display: inline-flex;
}
.marks__task--run {
  color: var(--run);
}
.marks__task--warn {
  color: var(--warn);
}
.marks__task--merged {
  color: var(--purple);
}
.marks__task--ok {
  color: var(--ok);
}
.marks__task--err {
  color: var(--err);
}
</style>
