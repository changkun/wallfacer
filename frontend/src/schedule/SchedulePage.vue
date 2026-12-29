<script setup lang="ts">
// Everything that has a time: events, the runs of routines and tasks that start
// later. As a list of the next days, with what the person should look at beside it, or as
// a week. An open event is beside its entry in both.
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { EditableEvent, EventPlan, Task } from '../api/types';
import { addDays, dateField, startOfDay, startOfWeek } from '../lib/days';
import { date, instant } from '../lib/format';
import { CALENDAR_PROBLEM } from '../lib/labels';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { PHONE, useMedia } from '../lib/useSize';
import RoutineDialog from '../routines/RoutineDialog.vue';
import RoutineList from '../routines/RoutineList.vue';
import { useTaskStore } from '../stores/tasks';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { barWidth } from '../ui/bar';
import FootButton from '../ui/FootButton.vue';
import InBar from '../ui/InBar.vue';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import PageTabs from '../ui/PageTabs.vue';
import AgendaView from './AgendaView.vue';
import { loadEvent, type Reach } from './changes';
import { eventEntries, eventKey, nextRuns, OWN, runEntries, taskEntries, type Entry } from './entries';
import EntryDialog from './EntryDialog.vue';
import EventDetails from './EventDetails.vue';
import EventWindow from './EventWindow.vue';
import ForYou from './ForYou.vue';
import { useForYou } from './useForYou';
import { useRuns, useSchedule } from './useSchedule';
import WeekView from './WeekView.vue';

const TABS = [{ id: 'agenda', label: 'Agenda' }, { id: 'week', label: 'Week' }, { id: 'routines', label: 'Routines' }] as const;
/** The agenda begins with so many days, and goes on with as many. */
const DAYS = 14;
/** Calendars are read 60 days ahead. */
const KNOWN_DAYS = 61;
/** From this width on the bar has room for the week beside the tabs. */
const WEEK_IN_BAR = 860;
const CALENDARS = '/settings?tab=calendars';

const route = useRoute();
const router = useRouter();
const now = useNow();
const tasks = useTaskStore();

const today = computed(() => startOfDay(now.value));
const inWeek = computed(() => route.query.tab === 'week');

// A narrow screen has room for three days of the week.
const few = useMedia('(max-width: 560px)');
const span = computed(() => (few.value ? 3 : 7));
const weekOf = (day: number) => (few.value ? startOfDay(day) : startOfWeek(day));
/** The day in the address, or else that of the open event. */
const asked = computed(() => new Date(route.query.day ? `${String(route.query.day)}T00:00` : String(route.query.at ?? '')).getTime() || today.value);
const week = computed(() => weekOf(asked.value));
const toWeek = (day: number) => router.replace({ query: { ...route.query, event: undefined, at: undefined, day: dateField(day) } });

const range = () => (inWeek.value ? [week.value, addDays(week.value, span.value)] : [today.value, addDays(today.value, KNOWN_DAYS)]) as [number, number];
const schedule = useSchedule(range);
const runs = useRuns(range);
const forYou = useForYou();
const phone = useMedia(PHONE);
/** The schedule. On a phone what waits is above the agenda, which comes with it so that nothing moves. */
const listed = {
  ...schedule,
  data: computed(() => (phone.value && !inWeek.value && !forYou.day.data.value && !forYou.day.error.value ? undefined : schedule.data.value)),
  loading: computed(() => schedule.loading.value || forYou.day.loading.value),
};
// A routine of every day would hide the events of the agenda.
const shownRuns = computed(() => (inWeek.value ? runs.data.value?.runs : nextRuns(runs.data.value?.runs ?? [])) ?? []);
const entries = computed(() => [
  ...eventEntries(schedule.data.value ?? { calendars: [], events: [] }), ...taskEntries(tasks.tasks), ...runEntries(shownRuns.value, tasks.tasks),
]);

const lastDay = computed(() => { const day = addDays(today.value, KNOWN_DAYS - 1); return date(day, day); });

const shown = ref(DAYS);
const agendaEnd = computed(() => addDays(today.value, Math.min(shown.value, KNOWN_DAYS)));
/** When the first entry begins that the agenda does not show yet. */
const next = computed(() => Math.min(...entries.value.map((e) => e.start).filter((start) => start >= agendaEnd.value && start < range()[1])));
/** Goes on with the next day that has something, so that there is always more to see. */
function showMore() {
  shown.value = Math.round((startOfDay(next.value) - today.value) / 86_400_000) + DAYS;
}

// The open event is in the address, so a reminder can lead to it.
const chosen = computed(() => {
  const { event, at } = route.query;
  const same = (schedule.data.value?.events ?? []).filter((e) => event && e.uid === event);
  // One that was moved meanwhile is found by its series.
  return same.find((e) => instant(e.start) === instant(String(at))) ?? same[0];
});
/** One that could not be read has no calendars here, but is connected. */
const connected = computed(() => schedule.data.value?.problems.length || schedule.data.value?.calendars.some((c) => c.id !== OWN));
const chosenKey = computed(() => (chosen.value ? eventKey(chosen.value) : ''));
const details = computed(() => ({ event: chosen.value!, calendar: schedule.data.value?.calendars.find((c) => c.id === chosen.value?.calendar), now: now.value }));
const show = (query: { event?: string; at?: string }, day = week.value) =>
  router.replace({ query: { ...route.query, event: undefined, at: undefined, ...query, day: inWeek.value ? dateField(day) : undefined } });

/** The dialog for a new routine, for one that is changed, or null. */
const routine = ref<Task | 'new' | null>(null);
const calendar = ref<HTMLElement | null>(null);
const pressed = ref<HTMLElement>();
function open({ event, task }: Entry, at: HTMLElement) {
  pressed.value = at;
  if (event) void show(event === chosen.value ? {} : { event: event.uid, at: event.start });
  else if (task?.kind === 'routine') routine.value = task;
  else if (task) void router.push(taskLink(task.id));
}

/** The dialog for a new entry, for one that is changed, or null. */
const writing = ref<{ at?: number; event?: EditableEvent; plan?: EventPlan } | null>(null);
const editing = useAction(async (reach: Reach) => {
  const { plan } = chosen.value!;
  const event = await loadEvent(chosen.value!, reach);
  writing.value = { event, plan: plan?.occurrence && !event.occurrence ? undefined : plan };
}, { failed: 'The event was not opened.' });

const adds = computed(() => (route.query.tab === 'routines'
  ? { label: 'New routine', run: () => { routine.value = 'new'; } }
  : { label: 'New event', run: () => { writing.value = {}; } }));

/** A press on a free place closes what is open first. */
function begin(at: number) {
  if (chosen.value) void show({});
  else writing.value = { at };
}

/** Goes to where it is, with an event open. A series that was changed can have begun long ago, and stays open as it is. */
function saved(at: number, event?: EditableEvent) {
  void schedule.reload();
  if (writing.value?.event && (event?.repeat || event?.other_repeat)) return;
  const query = event && { event: event.uid, at: event.start };
  const [from, to] = range();
  const day = startOfDay(at);
  // The agenda begins today and ends where calendars are not read any more.
  if (!inWeek.value && (at < from || at >= to)) void router.push({ query: { tab: 'week', day: dateField(day), ...query } });
  else void show(query ?? {}, at >= from && at < to ? undefined : day);
  shown.value = Math.max(shown.value, Math.round((day - today.value) / 86_400_000) + 1);
}
</script>

<template>
  <PageFrame width="full" :fill="inWeek">
    <template #actions>
      <FootButton :label="adds.label" @press="adds.run">
        <button type="button" class="btn quiet" :aria-label="adds.label" @click="adds.run"><AppIcon name="add" :size="14" /> <span class="topbar__word">New</span></button>
      </FootButton>
    </template>
    <PageTabs v-slot="{ tab }" label="Schedule" :tabs="TABS" of-page>
      <RoutineList v-if="tab === 'routines'" @open="routine = $event" />
      <div v-else class="schedule" :class="tab">
        <div ref="calendar" class="schedule__list">
          <InBar v-if="tab === 'week'" place="beside" :off="barWidth < WEEK_IN_BAR">
            <div class="schedule__week">
              <button type="button" class="icon-btn sm" :title="few ? 'Previous days' : 'Previous week'" :aria-label="few ? 'Previous days' : 'Previous week'" @click="toWeek(addDays(week, -span))"><AppIcon name="chevron-left" :size="15" /></button>
              <button type="button" class="icon-btn sm" :title="few ? 'Next days' : 'Next week'" :aria-label="few ? 'Next days' : 'Next week'" @click="toWeek(addDays(week, span))"><AppIcon name="chevron-right" :size="15" /></button>
              <span>{{ date(week, now) }} to {{ date(addDays(week, span - 1), now) }}</span>
              <button v-if="week !== weekOf(today)" type="button" class="btn quiet" @click="toWeek(today)">Today</button>
            </div>
          </InBar>
          <LoadState v-if="runs.error.value" :of="runs" failed="The routines could not be loaded." />
          <LoadState :of="listed" failed="The events could not be loaded.">
            <p v-for="p in schedule.data.value?.problems" :key="p.account" class="schedule__problem" role="status">
              <AppIcon name="alert" :size="13" />
              <span>{{ p.name || 'Connected calendars' }}: {{ CALENDAR_PROBLEM[p.code] }} <RouterLink class="link" :to="CALENDARS">Settings</RouterLink></span>
            </p>
            <WeekView v-if="tab === 'week'" :entries="entries" :from="week" :span="span" :now="now" :chosen="chosenKey" @open="open" @begin="begin" />
            <template v-else>
              <AgendaView :entries="entries" :from="today" :to="agendaEnd" :now="now" :chosen="chosenKey" @open="open" />
              <p v-if="!entries.length && !connected" class="schedule__connect">
                See your meetings here. <RouterLink class="btn sm" :to="CALENDARS" aria-label="Connect calendar">Connect</RouterLink>
              </p>
              <button v-if="Number.isFinite(next)" type="button" class="btn quiet" @click="showMore">More</button>
              <p v-else class="schedule__end">No more events until {{ lastDay }}.</p>
            </template>
          </LoadState>
        </div>
        <ForYou v-if="tab === 'agenda'" class="schedule__side" :of="forYou" :now="now" />
        <EventWindow v-if="chosen" :key="chosenKey" :within="calendar" :entries="entries" :pressed="pressed" :stays-within="inWeek" @close="show({})">
          <EventDetails v-bind="details" @close="show({})" @edit="editing.run" @changed="schedule.reload()" />
        </EventWindow>
      </div>
    </PageTabs>
    <EntryDialog v-if="writing" v-bind="writing" :calendars="schedule.data.value?.calendars" @close="writing = null" @saved="saved" />
    <RoutineDialog v-if="routine" :routine="routine === 'new' ? undefined : routine" @close="routine = null" />
  </PageFrame>
</template>

<style scoped>
.schedule {
  display: flex;
  align-items: flex-start;
  gap: 20px;
}
.schedule__list {
  flex: 1 1 0;
  min-width: 0;
}
.schedule.agenda > .schedule__list {
  max-width: 760px;
}
/* The week is as high as the window allows. */
.schedule.week {
  flex: 1 0 auto;
  align-items: stretch;
}
.schedule.week > .schedule__list {
  display: flex;
  flex-direction: column;
}
.schedule__week {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-left: 8px;
  white-space: nowrap;
}
.schedule__list > .schedule__week {
  margin: 0 0 8px;
}
.schedule__week > span {
  margin: 0 8px 0 4px;
}
.schedule__end {
  margin: 0;
  padding: 0 10px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.schedule__problem,
.schedule__connect {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 12px;
  padding: 0 10px;
  font-size: var(--fs-sm);
  line-height: 1.45;
  color: var(--ink-3);
}
.schedule__problem > svg {
  flex: none;
  color: var(--warn-ink);
}
.schedule__side {
  flex: 0 0 320px;
  box-sizing: border-box;
}
/* Where there is no room beside the list, what waits is above it. */
@media (max-width: 860px) {
  .schedule.agenda {
    flex-direction: column;
    align-items: stretch;
  }
  .schedule__side {
    order: -1;
    flex: none;
  }
}
</style>
