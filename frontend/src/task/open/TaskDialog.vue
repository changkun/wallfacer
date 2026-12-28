<script setup lang="ts">
// An open task: its state, what can be done with it, and all there is to know
// about it, in tabs. Mounted for one task at a time.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { api } from '../../api/client';
import type { SpanResult, TaskEvent, TaskRecord, TurnUsageRecord } from '../../api/types';
import { useThreadStore } from '../../comments/threads';
import { waitsForHost } from '../../landing/line';
import { ago, dateTime, duration } from '../../lib/format';
import { TASK_STATUS } from '../../lib/labels';
import { useNow } from '../../lib/useNow';
import { usePreviews } from '../../preview/previews';
import { useRulesStore } from '../../rules/rules';
import { inWorkspace, useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useTaskStore } from '../../stores/tasks';
import { teamNotes } from '../../team/here';
import { useTeamStore } from '../../team/team';
import AppDialog from '../../ui/AppDialog.vue';
import AppIcon from '../../ui/AppIcon.vue';
import { vMarker } from '../../ui/motion';
import { keepFresh } from '../../ui/keepFresh';
import { useResource } from '../../ui/resource';
import { hasWork } from '../actions';
import { taskName, useDependencies } from '../dependencies';
import { notesOf } from '../notes';
import { takenBackBy } from '../takeBack';
import { agentOfTurn } from '../turns';
import TaskNotes from '../TaskNotes.vue';
import ActivityTab from './ActivityTab.vue';
import ChangesTab from './ChangesTab.vue';
import { attemptStart, presentOf, runStart } from './events';
import HistoryTab from './HistoryTab.vue';
import { isWorking } from './live';
import OverviewTab from './OverviewTab.vue';
import PreviewTab from './PreviewTab.vue';
import { aboutTask } from './reply';
import { timelineOf } from './spans';
import TaskSide from './TaskSide.vue';
import TimelineTab from './TimelineTab.vue';
import VerificationTab from './VerificationTab.vue';

const props = defineProps<{
  task: TaskRecord;
  /** The tab that was asked for; without one, the task's state decides. */
  tab?: string;
}>();
const emit = defineEmits<{ close: []; 'update:tab': [tab: string] }>();

const tasks = useTaskStore();
const workspace = useOpenWorkspaceStore();
const previews = usePreviews();
const team = useTeamStore();
const rules = useRulesStore();
const waitsFor = useDependencies();
const now = useNow();

const TABS = [
  { id: 'overview', label: 'Overview' }, { id: 'activity', label: 'Activity' }, { id: 'changes', label: 'Changes' }, { id: 'preview', label: 'Preview' },
  { id: 'verification', label: 'Verification' }, { id: 'events', label: 'History' }, { id: 'timeline', label: 'Timeline' },
];
// A task that no agent has worked on has nothing to show on the others.
const untouched = computed(() => props.task.kind === 'routine'
  || (props.task.status === 'backlog' && !props.task.turns && !props.task.retry_history?.length));
// The app runs from the working copy, which is gone once the work has landed.
const runs = computed(() => !!previews.of(props.task.id) || (hasWork(props.task) && !props.task.deleted_at && !['done', 'cancelled'].includes(props.task.status)));
const tabs = computed(() => TABS.filter((t) => (untouched.value ? t.id === 'overview' || t.id === 'events' : t.id !== 'preview' || runs.value)));
const current = computed(() => tabs.value.find((t) => t.id === props.tab)?.id
  ?? (props.task.status === 'in_progress' ? 'activity' : 'overview'));

const strip = ref<HTMLElement | null>(null);
const selected = () => strip.value?.querySelector<HTMLElement>('[aria-selected="true"]');
// On a phone the tabs are wider than the screen.
const showSelected = () => selected()?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
onMounted(showSelected);
// The tab is in the address, which changes a moment after the key.
let byKeys = false;
const body = ref<HTMLElement | null>(null);
watch(current, () => {
  showSelected();
  // On a phone the tabs share one scrolling pane, which starts again with each.
  if (body.value) body.value.scrollTop = 0;
  if (byKeys) selected()?.focus();
  byKeys = false;
}, { flush: 'post' });
function step(by: number) {
  const at = tabs.value.findIndex((t) => t.id === current.value);
  byKeys = true;
  emit('update:tab', tabs.value[(at + by + tabs.value.length) % tabs.value.length].id);
}

const target = ref('');
function goto(comment: string) {
  target.value = '';
  void nextTick(() => { target.value = comment; });
  if (current.value !== 'changes') emit('update:tab', 'changes');
}

const working = () => isWorking(props.task);
const at = inWorkspace(`/tasks/${props.task.id}`);
const changed = [() => props.task.updated_at];
const events = keepFresh(useResource(async (signal) => (await api<TaskEvent[] | null>('GET', `${at}/events`, undefined, signal)) ?? [], { reloadOn: changed }), working);
const spans = keepFresh(useResource(async (signal) => (await api<{ spans: SpanResult[] | null }>('GET', `${at}/spans`, undefined, signal)).spans ?? [], { reloadOn: changed }), working);
const usage = useResource(async (signal) => (await api<TurnUsageRecord[] | null>('GET', `${at}/turn-usage`, undefined, signal)) ?? [], { reloadOn: changed });

// The comments that go with the next message are said beside its field, on several tabs.
const threads = useThreadStore();
useResource(() => threads.load(aboutTask(props.task.id)), { reloadOn: changed });

const history = computed(() => events.data.value ?? []);
const present = computed(() => presentOf(history.value, props.task));
const timeline = computed(() => timelineOf(spans.data.value ?? [], usage.data.value ?? [], {
  now: working() ? now.value : 0, working: working(), since: attemptStart(props.task), agentOf: (turn) => agentOfTurn(props.task, turn),
}));

const status = computed(() => TASK_STATUS[props.task.status]);
const notes = computed(() => (props.task.deleted_at ? [] : [...teamNotes(props.task, team, now.value), ...notesOf(props.task, {
  now: now.value, dependencies: waitsFor(props.task), takenBack: takenBackBy(props.task, tasks.tasks),
  turnsAlone: workspace.state?.workspace.turns_alone, implement: workspace.state?.automation.autoimplement, idleBy: rules.against('autoimplement'),
})]));
const age = computed(() => {
  const { task } = props;
  if (task.deleted_at) return `In the trash since ${dateTime(task.deleted_at, now.value)}${task.purge_at ? `, and gone for good after ${dateTime(task.purge_at, now.value)}` : ''}`;
  const began = task.status === 'in_progress' ? runStart(history.value) : NaN;
  if (!Number.isNaN(began)) return `Running for ${duration(Math.max(1000, Math.floor((now.value - began) / 1000) * 1000))}`;
  if (task.status === 'committing' || waitsForHost(task)) return `Accepted ${ago(task.landing?.accepted_at, now.value)}`;
  if (task.status === 'backlog') return `Created ${ago(task.created_at, now.value)}`;
  return `Last changed ${ago(task.updated_at, now.value)}`;
});
</script>

<template>
  <AppDialog open :title="taskName(task)" size="full" flush @close="emit('close')">
    <template #above-title>
      <div class="open-task__state">
        <span class="state" :class="[`state-${task.deleted_at ? 'neutral' : status.tone}`, { pulse: working() }]">{{ task.deleted_at ? 'Deleted' : task.archived ? `${status.label}, archived` : status.label }}</span>
        <span class="open-task__age">{{ age }}</span>
        <TaskNotes v-if="notes.length" class="open-task__notes" :notes="notes" />
      </div>
    </template>
    <template #tabs>
      <div ref="strip" v-marker class="tabs open-task__tabs" role="tablist" @keydown.right.prevent="step(1)" @keydown.left.prevent="step(-1)">
        <button
          v-for="t in tabs" :id="`open-task-${t.id}`" :key="t.id" type="button" class="tab" :class="{ on: t.id === current }" role="tab"
          :aria-selected="t.id === current" :tabindex="t.id === current ? 0 : -1" aria-controls="open-task-panel" @click="emit('update:tab', t.id)"
        >{{ t.label }}</button>
      </div>
    </template>
    <div ref="body" class="open-task">
      <div id="open-task-panel" :key="current" class="open-task__main" role="tabpanel" :aria-labelledby="`open-task-${current}`">
        <p v-if="events.error.value" class="open-task__problem" role="alert">
          <AppIcon name="alert" /> <span>The history of the task could not be loaded, so parts of it may be missing here. {{ events.error.value }}</span>
          <button type="button" class="btn quiet" :disabled="events.loading.value" @click="events.reload()">Try again</button>
        </p>
        <OverviewTab v-if="current === 'overview'" :task="task" :events="present" :usage="usage.data.value ?? []" @goto="goto" />
        <ActivityTab v-else-if="current === 'activity'" :task="task" />
        <ChangesTab v-else-if="current === 'changes'" :task="task" :target="target" @goto="goto" />
        <PreviewTab v-else-if="current === 'preview'" :task="task" :events="history" @goto="goto" />
        <VerificationTab v-else-if="current === 'verification'" :task="task" :events="present" />
        <HistoryTab v-else-if="current === 'events'" :task="task" :events="history" />
        <TimelineTab v-else :of="spans" :timeline="timeline" />
      </div>
      <TaskSide class="open-task__side" :task="task" :working="timeline.working" />
    </div>
  </AppDialog>
</template>

<style scoped>
.open-task__state {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  margin-bottom: 6px;
  line-height: 1.4;
}
.open-task__age {
  font-size: var(--fs-sm);
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
.open-task__notes {
  flex-direction: row;
  flex-wrap: wrap;
  gap: 2px 12px;
}
.open-task__tabs {
  flex: none;
  padding: 0 10px 8px;
  overflow-x: auto;
  overflow-y: hidden;
  border-bottom: 1px solid var(--rule);
  scrollbar-width: none;
}
.open-task__tabs > .tab {
  flex: none;
}
.open-task {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 300px;
  height: 100%;
}
.open-task__main,
.open-task__side {
  min-width: 0;
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.open-task__main {
  display: flex;
  flex-direction: column;
  gap: 20px;
  padding: 16px 20px 24px;
  /* What sticks to the top of the pane sticks to its edge, over the padding. */
  --pane-top: -16px;
}
.open-task__side {
  padding: 16px 20px 24px;
  border-left: 1px solid var(--rule);
}
.open-task__side :deep(.side__rest) {
  margin-top: 20px;
}
.open-task__problem {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 0;
  padding: 8px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-red);
}
.open-task__problem > svg {
  color: var(--err-ink);
}
.open-task__problem > span {
  flex: 1;
}
/* One column: what can be done, the tab, then the facts. */
@media (max-width: 900px) {
  .open-task {
    display: flex;
    flex-direction: column;
    height: 100%;
    overflow-y: auto;
    overscroll-behavior-y: contain;
  }
  .open-task__main {
    --pane-top: 0px;
    flex: none;
    overflow: visible;
  }
  .open-task__side {
    display: contents;
  }
  .open-task__side :deep(.landing) {
    order: -1;
    margin: 0;
    padding: 14px 20px 0;
  }
  .open-task__side :deep(.side__actions) {
    order: -1;
    margin: 0;
    padding: 14px 12px 0;
  }
  .open-task__side :deep(.side__rest) {
    margin: 0;
    padding: 16px 20px 24px;
    border-top: 1px solid var(--rule);
  }
}
</style>
