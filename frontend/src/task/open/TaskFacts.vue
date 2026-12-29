<script setup lang="ts">
// What there is to know of a task at a glance, in one line below its title: only what it has, and
// nothing that is as usual. On a phone it is what helps to decide; TaskDetails has the rest there.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { aloneIn, USUAL } from '../../agents/definitions';
import type { TaskRecord } from '../../api/types';
import { orderTags } from '../../board/tagBadge';
import { modelMark, modelOfTask } from '../../models/models';
import { cost, duration } from '../../lib/format';
import { specLink } from '../../lib/links';
import { isOver } from '../../lib/taskStatus';
import { PHONE, useMedia } from '../../lib/useSize';
import ProjectOf from '../../projects/ProjectOf.vue';
import { useProjectsStore } from '../../projects/projects';
import { useConfigStore } from '../../stores/config';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useTaskStore } from '../../stores/tasks';
import AppIcon from '../../ui/AppIcon.vue';
import LogoMark from '../../ui/LogoMark.vue';
import { usedOf } from '../budget';
import { issueOutcome, originTitle, placesOf } from '../issues';
import WorkflowLink from './WorkflowLink.vue';

const props = defineProps<{
  task: TaskRecord;
  /** How long agents and git have worked on it, in milliseconds. */
  working: number;
}>();

const config = useConfigStore();
const workspace = useOpenWorkspaceStore();
const tasks = useTaskStore();
const projects = useProjectsStore();
const phone = useMedia(PHONE);

const model = computed(() => modelMark(config.server, props.task));
const workflow = computed(() => (props.task.flow_id && props.task.flow_id !== USUAL ? props.task.flow_id : ''));

const budget = computed(() => usedOf(props.task));
/** What is used is part of its budget, where it has one. */
const used = computed(() => {
  const isBudgeted = (part: 'time' | 'cost') => budget.value.some((p) => p.of === part);
  const { cost_usd } = props.task.usage;
  return [
    ...budget.value.map(({ text, over }) => ({ text, title: 'Budget', over: over && !isOver(props.task) })),
    ...(props.working && props.task.turns && !isBudgeted('time') ? [{ text: duration(props.working), title: 'Working time', over: false }] : []),
    ...(cost_usd && !isBudgeted('cost') ? [{ text: cost(cost_usd), title: 'Cost', over: false }] : []),
  ];
});

const about = computed(() => {
  const { about: of, issue_outcome: outcome } = props.task;
  // An issue that could not be closed needs the person, on a phone too.
  if (!of || (phone.value && !outcome?.problem)) return null;
  return { text: originTitle(of, placesOf(workspace.state)), url: of.url, title: issueOutcome(props.task), problem: !!outcome?.problem };
});
// It matters only where another folder can have a spec at the same path.
const specFolder = computed(() => (workspace.folders.length > 1 ? workspace.folders.find((f) => f === props.task.spec_source_folder) : undefined));
const spec = computed(() => props.task.spec_source_path);
const tags = computed(() => (phone.value ? [] : orderTags(props.task.tags ?? [])));
</script>

<template>
  <ul class="facts" aria-label="Facts">
    <li v-if="projects.several && !phone"><ProjectOf :project="task.project" :work="{ tasks: [task.id] }" @moved="tasks.patch(task.id, { project: $event })" /></li>
    <li v-if="model" :title="modelOfTask(config.server, task)"><LogoMark :name="model.logo" plain :size="13" /> {{ model.name }}</li>
    <li v-if="workflow && !phone" :title="aloneIn(workflow) ? 'Agent' : 'Workflow'"><WorkflowLink :workflow="workflow" /></li>
    <li v-if="about" class="facts__long" :class="{ 'facts__warn': about.problem }" :title="about.title || about.text">
      <a v-if="about.url" :href="about.url" target="_blank" rel="noopener">{{ about.text }}</a><template v-else>{{ about.text }}</template>
    </li>
    <li v-if="spec" class="facts__long" title="Spec"><AppIcon name="plan" :size="13" /> <RouterLink :to="specLink(spec, specFolder)" :title="spec">{{ spec.split('/').at(-1)?.replace(/\.md$/, '') }}</RouterLink></li>
    <li v-for="t in tags" :key="t.label" title="Tag">{{ t.label }}</li>
    <li v-for="u in used" :key="u.text" class="facts__used" :class="{ 'facts__warn': u.over }" :title="u.title">{{ u.text }}</li>
  </ul>
</template>

<style scoped>
/* It goes on in a second line where it is longer than the window, and never to the side. */
.facts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 16px;
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  list-style: none;
  white-space: nowrap;
}
.facts > li {
  display: flex;
  flex: none;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  min-height: 24px;
}
.facts > .facts__long {
  max-width: min(320px, 100%);
  overflow: hidden;
}
/* A finger presses the whole height of the line. Its frame stays inside, where the line ends. */
.facts a {
  line-height: max(24px, var(--touch));
  outline-offset: -2px;
}
.facts__long > a {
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
@media (max-width: 860px) {
  .facts {
    column-gap: 12px;
  }
}
</style>
