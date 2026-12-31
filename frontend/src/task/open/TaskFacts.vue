<script setup lang="ts">
// What helps to decide about a task, in the line below its name: who works on it, what it was asked
// for in, and what it has taken. TaskDetails has the rest.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { TaskRecord } from '../../api/types';
import { t } from '../../i18n';
import PullLink from '../../landing/PullLink.vue';
import { pullsOf } from '../../landing/pulls';
import { modelMark } from '../../models/models';
import { cost, duration } from '../../lib/format';
import { specLink } from '../../lib/links';
import { isOver } from '../../lib/taskStatus';
import { useConfigStore } from '../../stores/config';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import AppIcon from '../../ui/AppIcon.vue';
import LogoMark from '../../ui/LogoMark.vue';
import { usedOf } from '../budget';
import { issueOutcome, originTitle, placesOf } from '../issues';
import { usedInAll } from '../parts';

const props = defineProps<{
  task: TaskRecord;
  /** How long agents and git have worked on it, in milliseconds. */
  working: number;
}>();

const config = useConfigStore();
const workspace = useOpenWorkspaceStore();

const model = computed(() => modelMark(config.server, props.task));

const budget = computed(() => usedOf(props.task));
/** What is used is part of its budget, where it has one. */
const used = computed(() => {
  const isBudgeted = (part: 'time' | 'cost') => budget.value.some((p) => p.of === part);
  const { cost_usd } = usedInAll(props.task).usage;
  const working = props.working + (props.task.parts?.worked_ms ?? 0);
  return [
    ...budget.value.map(({ text, over }) => ({ text, title: t('Budget'), over: over && !isOver(props.task) })),
    ...(working && props.task.turns && !isBudgeted('time') ? [{ text: duration(working), title: t('Working time'), over: false }] : []),
    ...(cost_usd && !isBudgeted('cost') ? [{ text: cost(cost_usd), title: t('Cost'), over: false }] : []),
  ];
});

/** An issue that could not be closed needs the person. Any other is among the details. */
const about = computed(() => {
  const { about: of, issue_outcome: outcome } = props.task;
  return of && outcome?.problem ? { text: originTitle(of, placesOf(workspace.state)), url: of.url, title: issueOutcome(props.task) } : null;
});
// It matters only where another folder can have a spec at the same path.
const specFolder = computed(() => (workspace.folders.length > 1 ? workspace.folders.find((f) => f === props.task.spec_source_folder) : undefined));
const spec = computed(() => props.task.spec_source_path);
const pulls = computed(() => pullsOf(props.task));
</script>

<template>
  <ul class="facts" aria-label="Facts">
    <li v-if="model"><LogoMark :name="model.logo" :label="model.name" :size="14" /></li>
    <li v-if="about" class="facts__long facts__warn" :title="about.title || about.text">
      <a v-if="about.url" class="reach" :href="about.url" target="_blank" rel="noopener"><span>{{ about.text }}</span></a><span v-else>{{ about.text }}</span>
    </li>
    <!-- One below the other would leave no room for a finger on each. -->
    <li v-if="spec || pulls.length" class="facts__ways">
      <PullLink v-for="pull in pulls" :key="pull.id" :pull="pull" />
      <span v-if="spec" class="facts__long" title="Spec"><AppIcon name="plan" :size="13" /> <RouterLink class="reach" :to="specLink(spec, specFolder)" :title="spec"><span>{{ spec.split('/').at(-1)?.replace(/\.md$/, '') }}</span></RouterLink></span>
    </li>
    <li v-for="u in used" :key="u.text" class="facts__used" :class="{ 'facts__warn': u.over }" :title="u.title">{{ u.text }}</li>
  </ul>
</template>

<style scoped>
/* They go on in the line that the state begins, and in a second one where it is full. */
.facts {
  display: contents;
  list-style: none;
}
.facts > li,
.facts__ways > .facts__long {
  display: flex;
  flex: none;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  white-space: nowrap;
}
.facts > .facts__long {
  max-width: min(320px, 100%);
}
.facts > .facts__ways {
  gap: 14px;
}
.facts__ways > .facts__long {
  flex: 0 1 auto;
  min-width: 0;
  max-width: 320px;
}
.facts__long > a {
  min-width: 0;
}
.facts__long span {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
}
.facts a:hover {
  color: var(--ink);
  text-decoration: underline;
}
.facts__used {
  font-variant-numeric: tabular-nums;
}
.facts > .facts__warn {
  color: var(--warn-ink);
}
</style>
