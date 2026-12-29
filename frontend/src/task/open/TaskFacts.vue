<script setup lang="ts">
// What there is to know of a task at a glance, in one line below its title: only what it has, and
// nothing that is as usual.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { aloneIn, nameOf, USUAL, useDefinitions } from '../../agents/definitions';
import type { TaskRecord } from '../../api/types';
import { orderTags } from '../../board/tagBadge';
import { modelMark, modelOfTask } from '../../models/models';
import { cost, duration } from '../../lib/format';
import { agentLink, specLink, workflowLink } from '../../lib/links';
import { isOver } from '../../lib/taskStatus';
import ProjectOf from '../../projects/ProjectOf.vue';
import { useProjectsStore } from '../../projects/projects';
import { useConfigStore } from '../../stores/config';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useTaskStore } from '../../stores/tasks';
import AppIcon from '../../ui/AppIcon.vue';
import LogoMark from '../../ui/LogoMark.vue';
import { usedOf } from '../budget';
import { issueOutcome, originName, placesOf } from '../issues';

const props = defineProps<{
  task: TaskRecord;
  /** How long agents and git have worked on it, in milliseconds. */
  working: number;
}>();

const config = useConfigStore();
const workspace = useOpenWorkspaceStore();
const tasks = useTaskStore();
const projects = useProjectsStore();
const definitions = useDefinitions();

const model = computed(() => modelMark(config.server, props.task));
const workflow = computed(() => (props.task.flow_id && props.task.flow_id !== USUAL ? props.task.flow_id : ''));
const byAgent = computed(() => aloneIn(workflow.value));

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
  if (!of) return null;
  return { text: `${of.kind === 'issue' ? `${originName(of, placesOf(workspace.state))} ` : ''}${of.title}`, url: of.url, title: issueOutcome(props.task), problem: !!outcome?.problem };
});
// It matters only where another folder can have a spec at the same path.
const specFolder = computed(() => (workspace.folders.length > 1 ? workspace.folders.find((f) => f === props.task.spec_source_folder) : undefined));
const spec = computed(() => props.task.spec_source_path);
const tags = computed(() => orderTags(props.task.tags ?? []));
</script>

<template>
  <ul class="facts" aria-label="Facts">
    <li v-if="projects.several"><ProjectOf :project="task.project" :work="{ tasks: [task.id] }" @moved="tasks.patch(task.id, { project: $event })" /></li>
    <li v-if="model" :title="modelOfTask(config.server, task)"><LogoMark :name="model.logo" plain :size="13" /> {{ model.name }}</li>
    <li v-if="workflow" :title="byAgent ? 'Agent' : 'Workflow'"><RouterLink :to="byAgent ? agentLink(byAgent) : workflowLink(workflow)">{{ definitions.data.value ? nameOf(definitions.data.value, workflow) : '' }}</RouterLink></li>
    <li v-if="about" class="facts__long" :class="{ 'facts__warn': about.problem }" :title="about.title || about.text">
      <a v-if="about.url" :href="about.url" target="_blank" rel="noopener">{{ about.text }}</a><template v-else>{{ about.text }}</template>
    </li>
    <li v-if="spec" class="facts__long" title="Spec"><AppIcon name="plan" :size="13" /> <RouterLink :to="specLink(spec, specFolder)" :title="spec">{{ spec.split('/').at(-1)?.replace(/\.md$/, '') }}</RouterLink></li>
    <li v-for="t in tags" :key="t.label" title="Tag">{{ t.label }}</li>
    <li v-for="u in used" :key="u.text" class="facts__used" :class="{ 'facts__warn': u.over }" :title="u.title">{{ u.text }}</li>
  </ul>
</template>

<style scoped>
/* One line, which goes on to the side where it is longer than the window. */
.facts {
  display: flex;
  align-items: center;
  gap: 16px;
  margin: 0;
  overflow: auto hidden;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  list-style: none;
  white-space: nowrap;
  scrollbar-width: none;
}
.facts > li {
  display: flex;
  flex: none;
  align-items: center;
  gap: 5px;
  min-height: max(24px, var(--touch));
}
.facts > .facts__long {
  max-width: 320px;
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
</style>
