<script setup lang="ts">
// Beside the open task: why its work has not landed, what can be done with it, what it waits for, how far its
// work is on the way to its users, and its facts.
import { computed, watch } from 'vue';
import { RouterLink } from 'vue-router';
import { api } from '../../api/client';
import type { Flow, TaskRecord } from '../../api/types';
import { orderTags } from '../../board/tagBadge';
import { modelName, modelOfTask } from '../../models/models';
import { cost, count, dateTime, duration, minutes, percent, tokens } from '../../lib/format';
import { specLink } from '../../lib/links';
import { basename } from '../../lib/paths';
import { useNow } from '../../lib/useNow';
import ChatName from '../../chat/ChatName.vue';
import NoteName from '../../notes/NoteName.vue';
import { useConfigStore } from '../../stores/config';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useTaskStore } from '../../stores/tasks';
import { titleOf } from '../../team/board';
import { useTeamStore } from '../../team/team';
import AppIcon from '../../ui/AppIcon.vue';
import CopyButton from '../../ui/CopyButton.vue';
import { useResource } from '../../ui/resource';
import { TASK_ACTIONS, mainActionFor, useTaskActions } from '../actions';
import { dependencies, useDependencies } from '../dependencies';
import { aboutName } from '../issues';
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
const waitsFor = useDependencies();
const now = useNow();

const main = computed(() => mainActionFor(props.task));
const offered = computed(() => actions.offered(props.task));
const inOrder = computed(() => [...offered.value].sort((a, b) => Number(b === main.value) - Number(a === main.value)));

const takesBack = computed(() => (props.task.takes_back ? [props.task.takes_back] : []));
watch(() => [...props.task.depends_on ?? [], ...takesBack.value], (ids) => {
  for (const id of ids) tasks.load(id).catch(() => { /* It stays unknown. */ });
}, { immediate: true });
const related = (ids: string[]) => dependencies({ depends_on: ids }, tasks.find);
const takenBack = computed(() => {
  const by = takenBackBy(props.task, tasks.tasks);
  return by ? related([by.id]) : [];
});

// One landing is what the state of the task says already.
const landings = computed(() => {
  const all = props.task.merges ?? [];
  return all.length > (props.task.status === 'done' ? 1 : 0) ? all : [];
});

const model = computed(() => modelOfTask(config.server, props.task));
const ownFleet = computed(() => (props.task.flow_id && props.task.flow_id !== 'implement' ? props.task.flow_id : ''));
const fleets = useResource(async (signal) => (ownFleet.value ? await api<Flow[] | null>('GET', '/api/flows', undefined, signal) ?? [] : []), { reloadOn: [ownFleet] });
// One that has been deleted since is known by its short name alone.
const fleet = computed(() => fleets.data.value?.find((f) => f.slug === ownFleet.value)?.name || ownFleet.value);
const usage = computed(() => {
  const u = props.task.usage;
  return { input: inputTokens(u), cached: u.cache_read_input_tokens, output: u.output_tokens, cost: u.cost_usd };
});
const limit = (spent: number, most: number | undefined) => {
  if (!most || most <= 0) return null;
  const share = Math.min(1, spent / most);
  return { most, share, level: share >= 0.9 ? 'high' : share >= 0.7 ? 'mid' : 'low' };
};
const costLimit = computed(() => limit(usage.value.cost, props.task.max_cost_usd));
const tokenLimit = computed(() => limit(usage.value.input, props.task.max_input_tokens));

const repositories = computed(() => Object.keys(props.task.worktree_paths ?? {}).map((path) => ({ path, name: basename(path) })));
// It matters only where another folder can have a spec at the same path.
const specFolder = computed(() => (workspace.folders.length > 1 ? workspace.folders.find((f) => f === props.task.spec_source_folder) : undefined));
const issue = computed(() => (props.task.about?.kind === 'issue' ? aboutName(props.task.about, workspace.state?.github ?? []) : ''));
const tags = computed(() => orderTags(props.task.tags ?? []));
const reporter = computed(() => {
  const wrote = props.task.shared && team.find(props.task.shared.id)?.reporter;
  return team.board && wrote ? titleOf(team.board.view, wrote) : '';
});
</script>

<template>
  <aside class="side">
    <TaskLanding :task="task" />
    <section v-if="offered.length" class="side__actions" aria-label="What can be done">
      <button
        v-for="id in inOrder" :key="id" type="button" class="btn" :class="id === main ? 'side__main' : ['quiet', { danger: TASK_ACTIONS[id].danger }]"
        :title="TASK_ACTIONS[id].title" :disabled="actions.busy(task)" @click="actions.run(task, id)"
      ><AppIcon :name="TASK_ACTIONS[id].icon" :size="13" /> {{ TASK_ACTIONS[id].label }}</button>
    </section>

    <div class="side__rest">
      <RelatedTasks title="Waits for" :tasks="waitsFor(task)" :asked="task.asked" />
      <RelatedTasks title="Taken back by" :tasks="takenBack" />
      <RelatedTasks title="Takes back" :tasks="related(takesBack)" />
      <TaskShipping :task="task" />

      <section>
        <h3>Details</h3>
        <dl>
          <template v-if="model"><dt>Model</dt><dd :title="model">{{ modelName(config.server, model) }}</dd></template>
          <template v-if="fleet"><dt>Fleet</dt><dd>{{ fleet }}</dd></template>
          <template v-if="working && task.turns"><dt>Worked for</dt><dd title="Without the time in which it waited">{{ duration(working) }}</dd></template>
          <template v-if="task.turns"><dt>Turns</dt><dd>{{ count(task.turns) }}</dd></template>
          <template v-if="usage.input || usage.output">
            <dt>Tokens</dt>
            <dd :title="`${count(usage.input)} in, of which ${count(usage.cached)} from the cache; ${count(usage.output)} out`">
              <span class="side__line">{{ tokens(usage.input) }} in<template v-if="usage.cached">, {{ tokens(usage.cached) }} cached</template></span>
              <span class="side__line">{{ tokens(usage.output) }} out</span>
            </dd>
          </template>
          <template v-if="usage.cost || costLimit">
            <dt>Cost</dt>
            <dd>
              {{ cost(usage.cost) }}<template v-if="costLimit"> of {{ cost(costLimit.most) }}
                <span class="side__bar" role="img" :aria-label="`${percent(costLimit.share)} spent`"><i :class="`is-${costLimit.level}`" :style="{ width: `${costLimit.share * 100}%` }" /></span>
              </template>
            </dd>
          </template>
          <template v-if="tokenLimit"><dt>Token limit</dt><dd>{{ tokens(tokenLimit.most) }} in, {{ percent(tokenLimit.share) }} used</dd></template>
          <dt>Time limit</dt><dd>{{ minutes(task.timeout || 60) }} for a run</dd>
          <template v-if="task.scheduled_at && task.status === 'backlog'"><dt>Starts</dt><dd>{{ dateTime(task.scheduled_at, now) }}</dd></template>
          <template v-if="landings.length"><dt>Landed</dt><dd><span v-for="m in landings" :key="m.at" class="side__line" :title="Object.entries(m.commits ?? {}).map(([folder, commit]) => `${basename(folder)}: ${commit.slice(0, 7)}`).join(', ')">{{ dateTime(m.at, now) }}</span></dd></template>
          <template v-if="task.branch_name"><dt>Branch</dt><dd class="side__copy"><span :title="task.branch_name">{{ task.branch_name }}</span><CopyButton :text="task.branch_name" label="Copy the name of the branch" /></dd></template>
          <template v-if="repositories.length"><dt>{{ repositories.length === 1 ? 'Folder' : 'Folders' }}</dt><dd><span v-for="r in repositories" :key="r.path" class="side__line" :title="r.path">{{ r.name }}</span></dd></template>
          <template v-if="task.about?.url"><dt>{{ issue ? 'Issue' : 'Repairs' }}</dt><dd>
            <a class="link" :href="task.about.url" target="_blank" rel="noopener">{{ issue ? `${issue} ` : '' }}{{ task.about.title }}</a>
            <span v-if="task.about.closes && task.status !== 'cancelled'" class="side__line side__quiet">Closes when the work is on the default branch</span>
          </dd></template>
          <template v-if="task.note_id"><dt>Comes from</dt><dd><NoteName :id="task.note_id" /></dd></template>
          <template v-else-if="task.from_chat"><dt>Comes from</dt><dd><ChatName :id="task.from_chat.chat" /></dd></template>
          <template v-if="task.spec_source_path"><dt>Spec</dt><dd><RouterLink class="link" :to="specLink(task.spec_source_path, specFolder)" :title="task.spec_source_path">{{ task.spec_source_path.split('/').at(-1)?.replace(/\.md$/, '') }}</RouterLink></dd></template>
          <template v-if="tags.length"><dt>Tags</dt><dd><span v-for="t in tags" :key="t.rawTag" class="side__line">{{ t.rawTag }}</span></dd></template>
          <template v-if="reporter"><dt>Written by</dt><dd>{{ reporter }}</dd></template>
          <dt>Created</dt><dd>{{ dateTime(task.created_at, now) }}</dd>
          <template v-if="task.started_at"><dt>First started</dt><dd>{{ dateTime(task.started_at, now) }}</dd></template>
          <dt>Last changed</dt><dd>{{ dateTime(task.updated_at, now) }}</dd>
          <dt>ID</dt><dd class="side__copy"><span :title="task.id">{{ task.id.slice(0, 8) }}</span><CopyButton :text="task.id" label="Copy the ID of the task" /></dd>
        </dl>
      </section>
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
.side__actions > .side__main {
  flex: 1 0 calc(100% - 16px);
  margin: 0 8px;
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
.side__bar {
  display: block;
  height: 3px;
  margin-top: 5px;
  overflow: hidden;
  border-radius: var(--r-pill);
  background: var(--rule-2);
}
.side__bar > i {
  display: block;
  height: 100%;
  background: var(--ok);
}
.side__bar > .is-mid { background: var(--warn); }
.side__bar > .is-high { background: var(--err); }
</style>
