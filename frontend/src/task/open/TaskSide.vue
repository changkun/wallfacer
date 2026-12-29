<script setup lang="ts">
// Beside the open task: why its work has not landed, what can be done with it, what it waits for, how far its
// work is on the way to its users, and its facts.
import { computed, watch } from 'vue';
import { RouterLink } from 'vue-router';
import { aloneIn, nameOf, USUAL, useDefinitions } from '../../agents/definitions';
import type { TaskRecord } from '../../api/types';
import { orderTags } from '../../board/tagBadge';
import { modelName, modelOfTask } from '../../models/models';
import { cost, count, dateTime, duration, tokens } from '../../lib/format';
import { agentLink, eventLink, specLink, workflowLink } from '../../lib/links';
import { basename } from '../../lib/paths';
import { useNow } from '../../lib/useNow';
import ChatName from '../../chat/ChatName.vue';
import NoteName from '../../notes/NoteName.vue';
import ProjectOf from '../../projects/ProjectOf.vue';
import { useProjectsStore } from '../../projects/projects';
import { eventTitle } from '../../schedule/entries';
import { useConfigStore } from '../../stores/config';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useTaskStore } from '../../stores/tasks';
import { titleOf } from '../../team/board';
import { useTeamStore } from '../../team/team';
import AppIcon from '../../ui/AppIcon.vue';
import AppMenu from '../../ui/AppMenu.vue';
import AtFoot from '../../ui/AtFoot.vue';
import CopyButton from '../../ui/CopyButton.vue';
import { RARE, mainActionFor, useTaskActions, type TaskAction } from '../actions';
import { usedOf } from '../budget';
import { dependencies, useDependencies } from '../dependencies';
import { issueName, placesOf } from '../issues';
import { inputTokens } from '../notes';
import { takenBackBy } from '../takeBack';
import RelatedTasks from './RelatedTasks.vue';
import TaskLanding from './TaskLanding.vue';
import TaskShipping from './TaskShipping.vue';

const props = defineProps<{
  task: TaskRecord;
  /** How long agents and git have worked on it, in milliseconds. */
  working: number;
}>();

const config = useConfigStore();
const workspace = useOpenWorkspaceStore();
const tasks = useTaskStore();
const actions = useTaskActions();
const team = useTeamStore();
const projects = useProjectsStore();
const waitsFor = useDependencies();
const now = useNow();

const main = computed(() => mainActionFor(props.task));
const offered = computed(() => actions.offered(props.task));
const frequent = computed(() => offered.value.filter((a) => a !== main.value && !RARE.has(a)));
// Alone, they need no menu.
const buttons = computed(() => (main.value || frequent.value.length ? frequent.value : offered.value));
const menu = computed(() => actions.menu(props.task, offered.value.filter((a) => a !== main.value && !buttons.value.includes(a))));
const named = (id: TaskAction) => ({ id, ...actions.named(props.task, id) });
const first = computed(() => main.value && named(main.value));

const takesBack = computed(() => (props.task.takes_back ? [props.task.takes_back] : []));
watch(() => [...props.task.depends_on ?? [], ...takesBack.value], (ids) => {
  for (const id of ids) tasks.load(id).catch(() => { /* It stays unknown. */ });
}, { immediate: true });
const related = (ids: string[]) => dependencies({ depends_on: ids }, tasks.find);
const takenBack = computed(() => {
  const by = takenBackBy(props.task, tasks.takingBack);
  return by ? related([by.id]) : [];
});

// One landing is what the state of the task says already.
const landings = computed(() => {
  const all = props.task.merges ?? [];
  return all.length > (props.task.status === 'done' ? 1 : 0) ? all : [];
});

const model = computed(() => modelOfTask(config.server, props.task));
const definitions = useDefinitions();
/** The usual one is not worth a row. */
const workflow = computed(() => (props.task.flow_id && props.task.flow_id !== USUAL ? props.task.flow_id : ''));
const byAgent = computed(() => aloneIn(workflow.value));
const usage = computed(() => {
  const u = props.task.usage;
  return { input: inputTokens(u), cached: u.cache_read_input_tokens, output: u.output_tokens, cost: u.cost_usd };
});
const budget = computed(() => usedOf(props.task));
/** What the budget says has no row of its own. */
const budgeted = (part: 'time' | 'cost') => budget.value.some((p) => p.of === part);

// It is a branch of the working copy, which git finds nowhere else until it is pushed for a pull request.
const pushed = computed(() => (Object.values(props.task.pulls ?? {}).some((p) => !p.merged) ? props.task.branch_name : undefined));

const repositories = computed(() => Object.keys(props.task.worktree_paths ?? {}).map((path) => ({ path, name: basename(path) })));
// It matters only where another folder can have a spec at the same path.
const specFolder = computed(() => (workspace.folders.length > 1 ? workspace.folders.find((f) => f === props.task.spec_source_folder) : undefined));
const issue = computed(() => (props.task.about?.kind === 'issue' ? issueName(props.task.about, placesOf(workspace.state)) : ''));
const tags = computed(() => orderTags(props.task.tags ?? []));
const reporter = computed(() => {
  const wrote = props.task.shared && team.find(props.task.shared.id)?.reporter;
  return team.board && wrote ? titleOf(team.board.view, wrote) : '';
});
</script>

<template>
  <aside class="side">
    <TaskLanding :task="task" />
    <section v-if="offered.length" class="side__actions" aria-label="Actions">
      <AtFoot v-if="first" as="step">
        <button type="button" class="btn side__main" :title="first.title" :disabled="actions.busy(task)" @click="actions.run(task, first.id)">
          <AppIcon :name="first.icon" :size="13" /> {{ first.label }}
        </button>
      </AtFoot>
      <span v-for="{ id, label, icon, title, danger } in buttons.map(named)" :key="id" class="side__action">
        <button type="button" class="btn quiet" :class="{ danger }" :title="title" :disabled="actions.busy(task)" @click="actions.run(task, id)"><AppIcon :name="icon" :size="13" /> {{ label }}</button>
        <AppMenu
          v-if="id === 'review'" :items="actions.otherReviews(task)" label="Other ways to review" icon="chevron-down" align="start" button-class="icon-btn sm side__ways"
          :disabled="actions.busy(task)" @select="actions.run(task, 'review', { review: $event })"
        />
      </span>
      <span v-if="menu.length" class="side__more"><AppMenu :items="menu" label="More actions" button-class="icon-btn sm" :disabled="actions.busy(task)" @select="actions.run(task, $event)" /></span>
    </section>

    <div class="side__rest">
      <RelatedTasks title="Blocked by" :tasks="waitsFor(task)" :asked="task.asked" />
      <RelatedTasks title="Reverted by" :tasks="takenBack" />
      <RelatedTasks title="Reverts" :tasks="related(takesBack)" />
      <TaskShipping :task="task" />

      <section aria-label="Details">
        <dl>
          <template v-if="projects.several"><dt>Project</dt><dd><ProjectOf :project="task.project" :work="{ tasks: [task.id] }" @moved="tasks.patch(task.id, { project: $event })" /></dd></template>
          <template v-if="model"><dt>Model</dt><dd :title="model">{{ modelName(config.server, model) }}</dd></template>
          <template v-if="workflow"><dt>{{ byAgent ? 'Agent' : 'Workflow' }}</dt><dd><RouterLink class="link" :to="byAgent ? agentLink(byAgent) : workflowLink(workflow)">{{ definitions.data.value ? nameOf(definitions.data.value, workflow) : '' }}</RouterLink></dd></template>
          <template v-if="working && task.turns && !budgeted('time')"><dt>Duration</dt><dd title="Excludes waiting time">{{ duration(working) }}</dd></template>
          <template v-if="usage.cost && !budgeted('cost')"><dt>Cost</dt><dd>{{ cost(usage.cost) }}</dd></template>
          <template v-if="budget.length"><dt>Budget</dt><dd><span v-for="p in budget" :key="p.of" class="side__line" :class="{ 'side__over': p.over }">{{ p.text }}</span></dd></template>
          <template v-if="task.about"><dt>{{ issue ? 'Issue' : 'Fixes' }}</dt><dd>
            <a v-if="task.about.url" class="link" :href="task.about.url" target="_blank" rel="noopener">{{ issue ? `${issue} ` : '' }}{{ task.about.title }}</a>
            <template v-else>{{ task.about.title }}</template>
            <span v-if="task.issue_outcome?.problem" class="side__line">Stays open. {{ task.issue_outcome.problem }}</span>
            <span v-else-if="task.about.closes && task.status !== 'cancelled'" class="side__line side__quiet">{{ task.issue_outcome ? 'Closed' : 'Closes when merged into the default branch' }}</span>
          </dd></template>
          <template v-if="task.spec_source_path"><dt>Spec</dt><dd><RouterLink class="link" :to="specLink(task.spec_source_path, specFolder)" :title="task.spec_source_path">{{ task.spec_source_path.split('/').at(-1)?.replace(/\.md$/, '') }}</RouterLink></dd></template>
          <template v-if="tags.length"><dt>Tags</dt><dd>{{ tags.map((t) => t.label).join(', ') }}</dd></template>
        </dl>
      </section>
      <details class="side__facts">
        <summary><AppIcon name="chevron-right" :size="11" /> More</summary>
        <dl>
          <template v-if="task.turns"><dt>Turns</dt><dd>{{ count(task.turns) }}</dd></template>
          <template v-if="usage.input || usage.output">
            <dt>Tokens</dt>
            <dd :title="`${count(usage.input)} input (${count(usage.cached)} cached), ${count(usage.output)} output`">
              <span class="side__line">{{ tokens(usage.input) }} input<template v-if="usage.cached">, {{ tokens(usage.cached) }} cached</template></span>
              <span class="side__line">{{ tokens(usage.output) }} output</span>
            </dd>
          </template>
          <template v-if="repositories.length && workspace.folders.length > 1"><dt>{{ repositories.length === 1 ? 'Folder' : 'Folders' }}</dt><dd><span v-for="r in repositories" :key="r.path" class="side__line" :title="r.path">{{ r.name }}</span></dd></template>
          <template v-if="pushed"><dt>Branch</dt><dd class="side__copy"><span :title="pushed">{{ pushed }}</span><CopyButton :text="pushed" label="Copy branch name" /></dd></template>
          <dt>Created</dt><dd>{{ dateTime(task.created_at, now) }}</dd>
          <template v-if="reporter"><dt>Created by</dt><dd>{{ reporter }}</dd></template>
          <template v-if="task.note_id"><dt>Created from</dt><dd><NoteName :id="task.note_id" /></dd></template>
          <template v-else-if="task.from_chat"><dt>Created from</dt><dd><ChatName :id="task.from_chat.chat" /></dd></template>
          <template v-else-if="task.from_event"><dt>Created from</dt><dd><RouterLink class="link" :to="eventLink(task.from_event)">{{ eventTitle(task.from_event) }}</RouterLink></dd></template>
          <template v-if="task.scheduled_at && task.status === 'backlog'"><dt>Starts</dt><dd>{{ dateTime(task.scheduled_at, now) }}</dd></template>
          <template v-if="task.started_at"><dt>Started</dt><dd>{{ dateTime(task.started_at, now) }}</dd></template>
          <template v-if="landings.length"><dt>Merged</dt><dd><span v-for="m in landings" :key="m.at" class="side__line" :title="Object.entries(m.commits ?? {}).map(([folder, commit]) => `${basename(folder)}: ${commit.slice(0, 7)}`).join(', ')">{{ dateTime(m.at, now) }}</span></dd></template>
          <dt>Updated</dt><dd>{{ dateTime(task.updated_at, now) }}</dd>
          <dt>ID</dt><dd class="side__copy"><span :title="task.id">{{ task.id.slice(0, 8) }}</span><CopyButton :text="task.id" label="Copy ID" /></dd>
        </dl>
      </details>
    </div>
  </aside>
</template>

<style scoped>
/* The words of the first one stand on the edge of the text below. */
.side__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 2px;
  margin: 0 -8px;
}
.side__actions .side__main {
  flex: 1 0 calc(100% - 16px);
  margin: 0 8px;
}
.side__more {
  margin-left: auto;
}
.side__action {
  display: inline-flex;
  align-items: center;
}
.side__facts > summary {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  list-style: none;
  cursor: pointer;
}
.side__facts > summary::-webkit-details-marker {
  display: none;
}
.side__facts > summary:hover {
  color: var(--ink);
}
.side__facts[open] > summary > svg {
  rotate: 90deg;
}
.side__rest {
  display: flex;
  flex-direction: column;
  gap: 20px;
}
h3 {
  margin: 0 0 6px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
dl {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 0 14px;
  margin: 0;
}
dt,
dd {
  min-width: 0;
  margin: 0;
  padding: 4px 0;
  font-size: var(--fs-base);
  line-height: 1.45;
}
dt {
  color: var(--ink-3);
  white-space: nowrap;
}
dd {
  overflow-wrap: anywhere;
}
.side__line {
  display: block;
}
.side__quiet {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.side__copy {
  display: flex;
  align-items: center;
  gap: 4px;
}
.side__copy > span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.side__copy > button {
  flex: none;
  margin: -4px 0;
}
.side__over {
  color: var(--warn-ink);
}
</style>
