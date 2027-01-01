<script setup lang="ts">
// An open task, over the page that it was opened on: its name and its state, and all there is to
// know about it, in tabs. What can be done with it is in the bar, and in a panel in the head of that
// (place.ts). Mounted for one task at a time.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import type { TaskRecord } from '../../api/types';
import { useThreadStore } from '../../comments/threads';
import { isReviewing } from '../../hooks/review';
import { t } from '../../i18n';
import { useWay } from '../../landing/way';
import { ago, dateTime, duration, instant } from '../../lib/format';
import { DOING } from '../../lib/labels';
import { useNow } from '../../lib/useNow';
import { PHONE, useMedia } from '../../lib/useSize';
import { usePreviews } from '../../preview/previews';
import { useRulesStore } from '../../rules/rules';
import { call } from '../../stores/call';
import { here, useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useTaskStore } from '../../stores/tasks';
import { teamNotes } from '../../team/here';
import { useTeamStore } from '../../team/team';
import AppIcon from '../../ui/AppIcon.vue';
import AtFoot from '../../ui/AtFoot.vue';
import { usePageHeading, type WayBack } from '../../ui/bar';
import InBar from '../../ui/InBar.vue';
import { vGoesOn } from '../../ui/goesOn';
import { vMarker } from '../../ui/motion';
import { keepFresh } from '../../ui/keepFresh';
import { useKeptEnd } from '../../ui/keptEnd';
import { usePageOver } from '../../ui/layers';
import { useResource } from '../../ui/resource';
import WayBackLink from '../../ui/WayBackLink.vue';
import { hasWork } from '../actions';
import { taskName, useDependencies } from '../dependencies';
import { takesMessages, unreadOf } from '../messages';
import { besideState, notesOf, questionOf, type Note } from '../notes';
import { doingNow } from '../now';
import { hasOpenParts, isAgentAtWork, isLeftToParts, isPart } from '../parts';
import { takenBackBy } from '../takeBack';
import { agentOfTurn } from '../turns';
import TaskNotes from '../TaskNotes.vue';
import ActivityTab from './ActivityTab.vue';
import ChangesTab from './ChangesTab.vue';
import { attemptStart, presentOf, stateStart } from './events';
import { useHistory } from './history';
import { isOver, isWorking } from '../../lib/taskStatus';
import OverviewTab from './OverviewTab.vue';
import { useTaskPlaceStore } from './place';
import PreviewTab from './PreviewTab.vue';
import { aboutTask, useReplyStore } from './reply';
import ReplyForm from './ReplyForm.vue';
import { timelineOf } from './spans';
import { storyOf } from './story';
import StoryView from './StoryView.vue';
import TaskActions from './TaskActions.vue';
import TaskFacts from './TaskFacts.vue';
import { stateOf } from '../state';

const props = defineProps<{
  task: TaskRecord;
  /** The tab that was asked for; without one it is the first. */
  tab?: string;
  /** The way back in the head of a panel, where that is not to the page beside it. */
  back?: WayBack;
}>();
const emit = defineEmits<{ leave: []; close: []; 'update:tab': [tab: string] }>();

const place = useTaskPlaceStore();

const tasks = useTaskStore();
const workspace = useOpenWorkspaceStore();
const previews = usePreviews();
const team = useTeamStore();
const rules = useRulesStore();
const waitsFor = useDependencies();
const now = useNow();
const way = useWay();

const TABS = [
  { id: 'overview', label: t('Overview') }, { id: 'activity', label: t('Activity') }, { id: 'changes', label: t('Changes') }, { id: 'preview', label: t('Preview') },
];
/** Tabs of earlier versions, which old links name, and where their content is now. */
const FORMER: Record<string, string> = { verification: 'overview', events: 'activity', timeline: 'activity' };
// A task that no agent has worked on has nothing to show on the others.
const untouched = computed(() => props.task.kind === 'routine'
  || (props.task.status === 'backlog' && !props.task.turns && !props.task.retry_history?.length));
// The app runs from the working copy, which is gone once the work has landed.
const runs = computed(() => !!previews.of(props.task.id) || (hasWork(props.task) && !isPart(props.task) && !props.task.deleted_at && !isOver(props.task)));
const tabs = computed(() => TABS.filter((t) => (untouched.value ? t.id === 'overview' || t.id === 'activity' : t.id !== 'preview' || runs.value)));
const current = computed(() => (tabs.value.find((t) => t.id === (FORMER[props.tab ?? ''] ?? props.tab)) ?? tabs.value[0]).id);
/** What is compared or tried out begins where the text does, and has the rest of the window. */
const isWide = computed(() => current.value === 'changes' || current.value === 'preview');

const page = ref<HTMLElement | null>(null);
const over = ref<HTMLElement | null>(null);
usePageOver(over, () => emit('leave'), page);
usePageHeading(() => place.whole);
const head = ref<HTMLElement | null>(null);
/** The name has gone beneath the bar, which has it then. */
const passed = ref(false);
function look() {
  const name = head.value?.querySelector<HTMLElement>('.open-task__name');
  if (!name) passed.value = false;
  else if (page.value) passed.value = page.value.scrollTop > name.offsetTop + name.offsetHeight - head.value!.offsetTop;
}

// What an agent asks is answered next. On a phone its keyboard would hide the question.
const isPhone = useMedia(PHONE);
onMounted(() => { if (!isPhone.value && questionOf(props.task)) void write(); });

/** Over all of the page, or as a panel again. The button for that is gone then. */
async function fill(on: boolean) {
  place.fill(on);
  await nextTick();
  look();
  page.value?.focus({ preventScroll: true });
}

const strip = ref<HTMLElement | null>(null);
const selected = () => strip.value?.querySelector<HTMLElement>('[aria-selected="true"]');
// On a phone the tabs are wider than the screen.
const showSelected = () => selected()?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
onMounted(showSelected);
// The tab is in the address, which changes a moment after the key.
let byKeys = false;
watch(current, () => {
  showSelected();
  // The tab begins at its beginning, and the row of the tabs stays where it was pressed.
  if (page.value && head.value) page.value.scrollTop = Math.min(page.value.scrollTop, head.value.offsetHeight);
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
useKeptEnd(foot, () => [page.value]);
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
  now: working() ? now.value : 0, working: isAgentAtWork(props.task), since: attemptStart(props.task), agentOf: (turn) => agentOfTurn(props.task, turn), task: props.task,
}));

const status = computed(() => stateOf(props.task));
const REVIEWING: Note = { text: DOING.review!, tone: 'run' };
const notes = computed(() => (props.task.deleted_at ? [] : besideState([...(isReviewing(props.task) ? [REVIEWING] : []), ...teamNotes(props.task, team, now.value), ...notesOf(props.task, {
  // The parts that one comes after are named below, and that it was stopped is its state.
  now: now.value, dependencies: isPart(props.task) ? [] : waitsFor(props.task), way: way(props.task), takenBack: takenBackBy(props.task, tasks.takingBack),
  // What pauses it has its line among what is open.
  implement: workspace.state?.automation.autoimplement, idleBy: rules.against('autoimplement'),
})], props.task.status).filter((n) => n.text !== status.value.label)));
const age = computed(() => {
  const { task } = props;
  if (task.deleted_at) {
    const since = dateTime(task.deleted_at, now.value);
    return task.purge_at ? t('In the trash since {0}, permanently deleted {1}', since, dateTime(task.purge_at, now.value)) : t('In the trash since {0}', since);
  }
  if (task.status === 'backlog') return t('Created {0}', ago(task.created_at, now.value));
  // While its parts go on, its own agent starts and stops many times.
  const inParts = task.status === 'in_progress' && (hasOpenParts(task) || isLeftToParts(task));
  const since = (inParts && instant(doingNow(task, undefined).since)) || (task.status === 'committing' && instant(task.landing?.accepted_at)) || stateStart(history.value) || instant(task.updated_at);
  if (['done', 'failed', 'cancelled'].includes(task.status)) return ago(since, now.value);
  return t('for {0}', { as: 'time' }, duration(Math.max(1000, Math.floor((now.value - since) / 1000) * 1000)));
});
</script>

<template>
  <template v-if="place.whole">
    <InBar v-if="passed" place="beside"><span class="topbar__open" :title="taskName(task)" aria-hidden="true">{{ taskName(task) }}</span></InBar>
    <InBar place="tools">
      <TaskActions :task="task" />
      <button v-if="place.canBePanel" type="button" class="icon-btn" aria-label="Side panel" title="Side panel" @click="fill(false)"><AppIcon name="collapse" :size="15" /></button>
    </InBar>
  </template>
  <section ref="over" class="open-task" :class="{ 'open-task--panel': !place.whole }" :role="place.whole ? 'main' : undefined" :aria-label="taskName(task)">
    <div v-if="!place.whole" class="open-task__top" data-grip>
      <WayBackLink v-if="back" :to="back" />
      <h2 v-else :title="taskName(task)">{{ taskName(task) }}</h2>
      <div class="open-task__tools">
        <TaskActions :task="task" in-panel />
        <button type="button" class="icon-btn" aria-label="Full width" title="Full width" @click="fill(true)"><AppIcon name="expand" :size="15" /></button>
        <button type="button" class="icon-btn" aria-label="Close" title="Close (Esc)" @click="emit('close')"><AppIcon name="close" /></button>
      </div>
    </div>
    <div ref="page" class="open-task__page" tabindex="-1" @scroll.passive="look">
      <header ref="head" class="open-task__head">
        <component :is="place.whole ? 'h1' : 'h2'" v-if="place.whole || back" class="open-task__name">{{ taskName(task) }}</component>
        <div class="open-task__line">
          <span class="open-task__state">
            <span class="state" :class="[`state-${task.deleted_at ? 'neutral' : status.tone}`, { pulse: working() }]">{{ task.deleted_at ? t('Deleted') : status.label }}</span>
            <span class="open-task__age">{{ age }}</span>
          </span>
          <span v-if="task.archived">Archived</span>
          <TaskNotes v-if="notes.length" class="open-task__notes" :notes="notes" />
          <TaskFacts :task="task" :working="timeline.working" />
        </div>
      </header>
      <div class="open-task__bar cover cover--head cover--below">
        <div ref="strip" v-marker v-goes-on class="tabs open-task__tabs" role="tablist" @keydown.right.prevent="step(1)" @keydown.left.prevent="step(-1)">
          <button
            v-for="one in tabs" :id="`open-task-${one.id}`" :key="one.id" type="button" class="tab" :class="{ on: one.id === current }" role="tab"
            :aria-selected="one.id === current" :tabindex="one.id === current ? 0 : -1" aria-controls="open-task-panel" @click="emit('update:tab', one.id)"
          >{{ one.label }}</button>
        </div>
      </div>
      <div id="open-task-panel" :key="current" class="open-task__panel" :class="{ 'open-task__panel--wide': isWide }" role="tabpanel" :aria-labelledby="`open-task-${current}`">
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
    </div>
    <AtFoot v-if="writes" v-slot="{ there }">
      <div ref="foot" :class="there ? 'open-task__there' : 'open-task__foot cover cover--foot'"><ReplyForm ref="form" class="open-task__reply" :task="task" :beside-comments="current === 'changes'" @goto="goto" /></div>
    </AtFoot>
  </section>
</template>

<style scoped>
/* It has the place of the page below it, and scrolls beneath the bar as every page does. */
.open-task {
  --column: 760px;
  --side: max(20px, calc((100% - var(--column)) / 2));
  /* What the bar and the tabs cover of what scrolls beneath them. */
  --above-files: calc(var(--under-bar, 0px) + var(--h-control) + 6px);
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
}
/* What scrolls ends at the field for the next message, which stands still. */
.open-task__page {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden auto;
  overscroll-behavior-y: contain;
  outline: none;
}
/* The room for the bar is a margin here: what sticks is held off by a padding of the page too. */
.open-task__head {
  flex: none;
  margin-top: var(--under-bar, 0px);
  padding: 20px var(--side) 10px;
}
/* The head of a panel stands still. What can be done keeps its place beside a long name. */
.open-task__top {
  display: flex;
  flex: none;
  align-items: flex-start;
  gap: 12px;
  padding: 10px 10px 0 var(--side);
}
.open-task__top > h2 {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  flex: 1;
  min-width: 0;
  margin: 0;
  padding-top: calc((var(--h-button) - 24px) / 2);
  overflow: hidden;
  color: var(--ink);
  font-size: var(--fs-lg);
  font-weight: var(--fw-strong);
  letter-spacing: var(--ls-title);
  line-height: 24px;
  overflow-wrap: anywhere;
}
.open-task__tools {
  display: flex;
  flex: none;
  align-items: center;
  gap: 2px;
  height: var(--h-button);
  margin-left: auto;
}
/* What stands at its foot has a ground of its own. */
.open-task--panel {
  overflow: hidden;
  border-radius: inherit;
}
.open-task--panel .open-task__head {
  padding-top: 0;
}
.open-task__name {
  margin: 0;
  color: var(--ink);
  font-size: var(--fs-xl);
  font-weight: var(--fw-strong);
  letter-spacing: var(--ls-title);
  line-height: 1.4;
  overflow-wrap: anywhere;
}
/* One calm line: how it stands, and what helps to decide. */
.open-task__line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 14px;
  margin-top: 2px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: 24px;
}
.open-task__state {
  display: flex;
  align-items: center;
  gap: 8px;
}
.open-task__age {
  font-variant-numeric: tabular-nums;
}
.open-task__notes {
  gap: 0 14px;
  line-height: inherit;
}
/* The words of the tabs begin where the text does, and their grounds before it. */
.open-task__bar {
  position: sticky;
  top: var(--under-bar, 0px);
  z-index: 2;
  flex: none;
  padding: 0 calc(var(--side) - 10px) 6px;
}
.open-task__tabs {
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
}
.open-task__tabs > .tab {
  flex: none;
}
.open-task__panel {
  display: flex;
  flex: 1 0 auto;
  flex-direction: column;
  gap: 20px;
  min-width: 0;
  padding: 14px var(--side) calc(28px + var(--foot-room));
}
/* Code and an app begin with the text, and end where the window does. */
.open-task__panel--wide {
  padding-right: 20px;
}
.open-task__panel--wide :deep(.markdown-text > :is(p, ul, ol, blockquote)) {
  max-width: var(--column);
}
/* What Tab reaches is left neither beneath the field nor beneath the tabs. */
.open-task__panel :deep(:is(a, button, input, summary, [tabindex])) {
  scroll-margin-block: calc(var(--above-files) + 10px) 80px;
}
/* A long text and what waits scroll inside of it. */
.open-task__foot {
  --md-max: 28vh;
  position: relative;
  flex: none;
  min-width: 0;
  padding: 0 var(--side) var(--write-below);
}
:is(.open-task__foot, .open-task__there) :deep(.queue) {
  max-height: 116px;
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
@media (max-width: 860px) {
  .open-task {
    --side: var(--phone-side);
    --above-files: calc(var(--under-bar, 0px) + var(--touch) + 6px);
  }
  .open-task__head {
    padding-top: 12px;
  }
  .open-task__bar {
    padding-inline: var(--side);
  }
}
</style>
