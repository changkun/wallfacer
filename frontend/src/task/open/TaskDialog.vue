<script setup lang="ts">
// An open task: its state, what can be done with it, and all there is to know
// about it, in tabs. Mounted for one task at a time.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import type { TaskRecord } from '../../api/types';
import { useThreadStore } from '../../comments/threads';
import { isReviewing } from '../../hooks/review';
import { useWay } from '../../landing/way';
import { ago, dateTime, duration, instant } from '../../lib/format';
import { TASK_STATUS } from '../../lib/labels';
import { useNow } from '../../lib/useNow';
import { usePreviews } from '../../preview/previews';
import { useRulesStore } from '../../rules/rules';
import { call } from '../../stores/call';
import { here, useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useTaskStore } from '../../stores/tasks';
import { teamNotes } from '../../team/here';
import { useTeamStore } from '../../team/team';
import AppDialog from '../../ui/AppDialog.vue';
import AppIcon from '../../ui/AppIcon.vue';
import AtFoot from '../../ui/AtFoot.vue';
import { vMarker } from '../../ui/motion';
import { keepFresh } from '../../ui/keepFresh';
import { useKeptEnd } from '../../ui/keptEnd';
import { useResource } from '../../ui/resource';
import { hasWork } from '../actions';
import { taskName, useDependencies } from '../dependencies';
import { takesMessages, unreadOf } from '../messages';
import { besideState, notesOf, type Note } from '../notes';
import { takenBackBy } from '../takeBack';
import { agentOfTurn } from '../turns';
import TaskNotes from '../TaskNotes.vue';
import ActivityTab from './ActivityTab.vue';
import ChangesTab from './ChangesTab.vue';
import { attemptStart, presentOf, stateStart } from './events';
import { useHistory } from './history';
import { isOver, isWorking } from '../../lib/taskStatus';
import OverviewTab from './OverviewTab.vue';
import PreviewTab from './PreviewTab.vue';
import { aboutTask, useReplyStore } from './reply';
import ReplyForm from './ReplyForm.vue';
import { timelineOf } from './spans';
import TaskSide from './TaskSide.vue';
import { storyOf } from './story';
import StoryView from './StoryView.vue';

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
const way = useWay();

const TABS = [
  { id: 'overview', label: 'Overview' }, { id: 'activity', label: 'Activity' }, { id: 'changes', label: 'Changes' }, { id: 'preview', label: 'Preview' },
];
/** Tabs of earlier versions, which old links name, and where their content is now. */
const FORMER: Record<string, string> = { verification: 'overview', events: 'activity', timeline: 'activity' };
// A task that no agent has worked on has nothing to show on the others.
const untouched = computed(() => props.task.kind === 'routine'
  || (props.task.status === 'backlog' && !props.task.turns && !props.task.retry_history?.length));
// The app runs from the working copy, which is gone once the work has landed.
const runs = computed(() => !!previews.of(props.task.id) || (hasWork(props.task) && !props.task.deleted_at && !isOver(props.task)));
const tabs = computed(() => TABS.filter((t) => (untouched.value ? t.id === 'overview' || t.id === 'activity' : t.id !== 'preview' || runs.value)));
// Fits the state in which the task is opened. The agent may begin or end while the person reads.
const first = props.task.status === 'in_progress' ? 'activity' : 'overview';
const current = computed(() => (tabs.value.find((t) => t.id === (FORMER[props.tab ?? ''] ?? props.tab)) ?? tabs.value.find((t) => t.id === first) ?? tabs.value[0]).id);

const strip = ref<HTMLElement | null>(null);
const selected = () => strip.value?.querySelector<HTMLElement>('[aria-selected="true"]');
// On a phone the tabs are wider than the screen.
const showSelected = () => selected()?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
onMounted(showSelected);
// The tab is in the address, which changes a moment after the key.
let byKeys = false;
// What scrolls: the part beside the facts, and on a phone the whole.
const body = ref<HTMLElement | null>(null);
const main = ref<HTMLElement | null>(null);
watch(current, () => {
  showSelected();
  for (const pane of [body.value, main.value]) if (pane) pane.scrollTop = 0;
  if (byKeys) selected()?.focus();
  byKeys = false;
}, { flush: 'post' });
function step(by: number) {
  const at = tabs.value.findIndex((t) => t.id === current.value);
  byKeys = true;
  emit('update:tab', tabs.value[(at + by + tabs.value.length) % tabs.value.length].id);
}

// The field for the next message is the same one on every tab.
const replies = useReplyStore();
// The prompt of a task in the backlog can still be changed, so it needs no message.
const writes = computed(() => (props.task.status !== 'backlog' && takesMessages(props.task)) || unreadOf(props.task).length > 0 || replies.of(props.task.id).at > 0);
const form = ref<InstanceType<typeof ReplyForm> | null>(null);
const foot = ref<HTMLElement | null>(null);
useKeptEnd(foot, () => [body.value, main.value]);
/** It becomes smaller again only after a press elsewhere is over, or that would miss what it was for. */
const writing = ref(false);
watch(current, () => { writing.value = false; });
// What others say comes in between, so the field may only have come with it.
async function write() {
  await nextTick();
  form.value?.focus();
}

const target = ref('');
function goto(comment: string) {
  target.value = '';
  void nextTick(() => { target.value = comment; });
  if (current.value !== 'changes') emit('update:tab', 'changes');
}

const working = () => isWorking(props.task);
const at = { within: here(), id: props.task.id };
const changed = [() => props.task.updated_at];
const events = keepFresh(useHistory(props.task.id, changed), working);
// The times are those of entries in the history.
const spans = useResource(async (signal) => (await call('GET /tasks/{id}/spans', { ...at, signal })).spans, { reloadOn: [() => events.data.value?.length] });
const usage = useResource((signal) => call('GET /tasks/{id}/turn-usage', { ...at, signal }), { reloadOn: changed });

// The comments that go with the next message are said beside its field.
const threads = useThreadStore();
useResource(() => threads.load(aboutTask(props.task.id)), { reloadOn: changed });

const history = computed(() => events.data.value ?? []);
const present = computed(() => presentOf(history.value, props.task));
const timeline = computed(() => timelineOf(spans.data.value ?? [], usage.data.value ?? [], {
  now: working() ? now.value : 0, working: working(), since: attemptStart(props.task), agentOf: (turn) => agentOfTurn(props.task, turn), task: props.task,
}));

const status = computed(() => TASK_STATUS[props.task.status]);
const REVIEWING: Note = { text: 'Reviewing', tone: 'run' };
const notes = computed(() => (props.task.deleted_at ? [] : besideState([...(isReviewing(props.task) ? [REVIEWING] : []), ...teamNotes(props.task, team, now.value), ...notesOf(props.task, {
  now: now.value, dependencies: waitsFor(props.task), way: way(props.task), takenBack: takenBackBy(props.task, tasks.takingBack),
  turnsAlone: workspace.state?.workspace.turns_alone, implement: workspace.state?.automation.autoimplement, idleBy: rules.against('autoimplement'),
})])));
const age = computed(() => {
  const { task } = props;
  if (task.deleted_at) return `In the trash since ${dateTime(task.deleted_at, now.value)}${task.purge_at ? `, permanently deleted ${dateTime(task.purge_at, now.value)}` : ''}`;
  if (task.status === 'backlog') return `Created ${ago(task.created_at, now.value)}`;
  const since = (task.status === 'committing' && instant(task.landing?.accepted_at)) || stateStart(history.value) || instant(task.updated_at);
  if (['done', 'failed', 'cancelled'].includes(task.status)) return ago(since, now.value);
  return `for ${duration(Math.max(1000, Math.floor((now.value - since) / 1000) * 1000))}`;
});
</script>

<template>
  <AppDialog open :title="taskName(task)" size="full" flush @close="emit('close')">
    <template #above-title>
      <div class="open-task__state">
        <span class="state" :class="[`state-${task.deleted_at ? 'neutral' : status.tone}`, { pulse: working() }]">{{ task.deleted_at ? 'Deleted' : status.label }}</span>
        <span class="open-task__age">{{ age }}</span>
        <span v-if="task.archived" class="open-task__age">Archived</span>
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
      <div ref="main" class="open-task__main">
        <div id="open-task-panel" :key="current" class="open-task__panel" role="tabpanel" :aria-labelledby="`open-task-${current}`" @click="writing = false">
          <p v-if="events.error.value" class="open-task__problem" role="alert">
            <AppIcon name="alert" /> <span>The history could not be loaded. {{ events.error.value }}</span>
            <button type="button" class="btn quiet" :disabled="events.loading.value" @click="events.reload()">Retry</button>
          </p>
          <OverviewTab v-if="current === 'overview'" :task="task" :events="present" @write="write" />
          <StoryView v-else-if="current === 'activity' && untouched" :task="task" :story="storyOf({ task, events: history, turns: [], usage: [], working: false })" />
          <ActivityTab v-else-if="current === 'activity'" :task="task" :events="events" :usage="usage.data.value ?? []" :spans="spans" :timeline="timeline" />
          <ChangesTab v-else-if="current === 'changes'" :task="task" :target="target" />
          <PreviewTab v-else :task="task" :events="history" @write="write" />
        </div>
        <AtFoot v-if="writes" v-slot="{ there }">
          <div ref="foot" :class="there ? 'open-task__there' : 'open-task__foot frost frost--foot'"><ReplyForm ref="form" v-model:used="writing" :task="task" @goto="goto" /></div>
        </AtFoot>
      </div>
      <TaskSide class="open-task__side" :task="task" :working="timeline.working" @click="writing = false" />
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
/* What is pressed around a tab is not cut off. */
@media (max-width: 860px) {
  .open-task__tabs {
    padding-block: 5px;
  }
}
@media (max-width: 480px) {
  .open-task__tabs {
    gap: 0;
  }
  .open-task__tabs > .tab {
    --between: 0px;
    padding: 0 8px;
  }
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
}
.open-task__panel {
  display: flex;
  flex: 1 0 auto;
  flex-direction: column;
  gap: 20px;
  min-width: 0;
  padding: 16px 20px 24px;
}
/* A line that is read is no longer than in a chat. Tables and code have the whole width. */
.open-task__panel :deep(.markdown-text > :is(p, ul, ol, blockquote)) {
  max-width: 760px;
}
/* What Tab reaches is not left beneath the field. */
.open-task__panel :deep(:is(a, button, input, summary, [tabindex])) {
  scroll-margin-bottom: 80px;
}
/* The tab goes on beneath it. A long text and what waits scroll inside of it. */
.open-task__foot {
  --frost-on: var(--bg-card);
  --md-max: 28vh;
  position: sticky;
  /* A browser leaves a line free below what has a fraction of a pixel. */
  bottom: -1px;
  flex: none;
  min-width: 0;
  margin-bottom: -1px;
  padding: 0 20px 17px;
}
:is(.open-task__foot, .open-task__there) :deep(.queue) {
  max-height: 116px;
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
/* One column: what can be done, the tab, the facts, and the field at the foot of the screen. */
@media (max-width: 900px) {
  .open-task {
    display: flex;
    flex-direction: column;
    height: 100%;
    overflow-y: auto;
    overscroll-behavior-y: contain;
  }
  .open-task__main,
  .open-task__side {
    display: contents;
  }
  .open-task__panel {
    flex: none;
  }
  .open-task__foot {
    order: 1;
    margin-top: auto;
    padding-bottom: calc(13px + env(safe-area-inset-bottom, 0px));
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
    padding: 16px 20px calc(24px + var(--foot-room));
    border-top: 1px solid var(--rule);
  }
}
</style>
