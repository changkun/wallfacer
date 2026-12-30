<script setup lang="ts">
// The specs of a project by their status, each with its next step. One opens on the page of the
// plan, which then lists those of this project.
import { computed } from 'vue';
import { inColumns } from '../plan/groups';
import { useLiveSpecs } from '../plan/liveSpecs';
import { nameOf, statusOf } from '../plan/specStatus';
import { useSpecsLoad } from '../plan/specsLoad';
import { useSpecSteps } from '../plan/steps';
import { isArchived } from '../plan/tree';
import { useSpecLink } from '../plan/useSpecLink';
import { useSpecStore, type Spec } from '../stores/specs';
import LoadState from '../ui/LoadState.vue';
import LineGroup from './LineGroup.vue';
import { FIRST, useProjectsStore } from './projects';
import type { Line } from './work';

const props = defineProps<{ project: string; words: string }>();
const projects = useProjectsStore();
const specs = useSpecStore();
const link = useSpecLink();
const { actions, steps, nextOf } = useSpecSteps();
useLiveSpecs();
const list = useSpecsLoad();

function lineOf(spec: Spec): Line & { spec: Spec } {
  const { glyph, label } = statusOf(spec);
  return {
    id: `${spec.workspace}\n${spec.path}`, name: nameOf(spec), to: link(spec.path, spec.workspace), glyph, state: label, beside: '', spec,
    before: () => { projects.show(props.project); },
  };
}
function stepOf(spec: Spec) {
  const next = nextOf(spec);
  return next?.step ? { ...steps[next.step], title: next.reason ?? steps[next.step].hint } : undefined;
}
const mine = computed(() => specs.tree.filter((spec) => (spec.project ?? FIRST) === props.project && !isArchived(spec)));
const groups = computed(() => inColumns(mine.value, { text: props.words, shows: () => true, order: 'plan' }).filter((g) => g.shown.length));
</script>

<template>
  <LoadState :of="list" failed="The specs could not be loaded." :lines="8">
    <div class="project-plan">
      <LineGroup v-for="g in groups" :key="g.id" :name="g.name" :glyph="g.glyph ?? 'ready'" :share="g.share" :lines="g.shown.map(lineOf)">
        <template #end="{ line }">
          <button v-if="stepOf(line.spec)" type="button" class="btn quiet at-end" :title="stepOf(line.spec)!.title" :aria-label="t('{0} “{1}”', stepOf(line.spec)!.label, line.name)" :disabled="actions.busy()" @click="stepOf(line.spec)!.run(line.spec)">{{ stepOf(line.spec)!.label }}</button>
        </template>
      </LineGroup>
      <p v-if="!groups.length" class="list-none">{{ mine.length ? t('No specs match “{0}”.', words.trim()) : t('No specs yet') }}</p>
    </div>
  </LoadState>
</template>

<style scoped>
.project-plan {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
</style>
