<script setup lang="ts">
// Everything that has a time: events, the runs of routines and tasks that start
// later. As a list of the next days, with the open event beside it or else what the
// person should look at, or as a week, with the open event over it.
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { EditableEvent, EventPlan, Task } from '../api/types';
import { addDays, dateField, startOfDay, startOfWeek } from '../lib/days';
import { date, instant } from '../lib/format';
import { CALENDAR_PROBLEM } from '../lib/labels';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useMedia } from '../lib/useSize';
import RoutineDialog from '../routines/RoutineDialog.vue';
import RoutineList from '../routines/RoutineList.vue';
import { useTaskStore } from '../stores/tasks';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import PageTabs from '../ui/PageTabs.vue';
import AgendaView from './AgendaView.vue';
import { loadEvent, type Reach } from './changes';
import { eventEntries, eventKey, OWN, runEntries, taskEntries, type Entry } from './entries';
import EntryDialog from './EntryDialog.vue';
import EventDetails from './EventDetails.vue';
import ForYou from './ForYou.vue';
import { useRuns, useSchedule } from './useSchedule';
import WeekView from './WeekView.vue';

const TABS = [{ id: 'agenda', label: 'Agenda' }, { id: 'week', label: 'Week' }, { id: 'routines', label: 'Routines' }] as const;
/** The agenda begins with so many days, and goes on with as many. */
const DAYS = 14;
/** Calendars are read 60 days ahead. */
const KNOWN_DAYS = 61;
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
const entries = computed(() => [
  ...eventEntries(schedule.data.value ?? { calendars: [], events: [] }), ...taskEntries(tasks.tasks), ...runEntries(runs.data.value?.runs ?? [], tasks.tasks),
]);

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
const calendar = computed(() => schedule.data.value?.calendars.find((c) => c.id === chosen.value?.calendar));
const show = (query: { event?: string; at?: string }) =>
  router.replace({ query: { ...route.query, event: undefined, at: undefined, ...query, day: inWeek.value ? dateField(week.value) : undefined } });

/** The dialog for a new routine, for one that is changed, or null. */
const routine = ref<Task | 'new' | null>(null);
function open({ event, task }: Entry) {
  if (event) void show(event === chosen.value ? {} : { event: event.uid, at: event.start });
  else if (task?.kind === 'routine') routine.value = task;
  else if (task) void router.push(taskLink(task.id));
}

// Over the week, on the half in which the event is not, so that no day moves or shrinks.
const calendarBox = ref<HTMLElement | null>(null);
const over = ref<HTMLElement | null>(null);
const onTheLeft = computed(() => !!chosen.value && instant(chosen.value.start) >= addDays(week.value, span.value / 2));
useLayer(over, () => inWeek.value && !!chosen.value, { modal: false, anchor: calendarBox, close: () => { void show({}); } });

/** The dialog for a new entry, for one that is changed, or null. */
const writing = ref<{ at?: number; event?: EditableEvent; plan?: EventPlan } | null>(null);
const editing = useAction(async (reach: Reach) => {
  const { plan } = chosen.value!;
  const event = await loadEvent(chosen.value!, reach);
  writing.value = { event, plan: plan?.occurrence && !event.occurrence ? undefined : plan };
}, { failed: 'The event was not opened.' });

/** A press on a free place closes what is open first. */
function begin(at: number) {
  if (chosen.value) void show({});
  else writing.value = { at };
}

/** One alone that was moved stays open. A series is found by its name. */
function saved(event?: EditableEvent) {
  if (event && writing.value?.event && !event.repeat && !event.other_repeat) void show({ event: event.uid, at: event.start });
  void schedule.reload();
}
</script>

<template>
  <PageFrame title="Schedule" width="full" :fill="inWeek">
    <template #actions>
      <button v-if="route.query.tab === 'routines'" type="button" class="btn" @click="routine = 'new'"><AppIcon name="add" :size="13" /> New routine</button>
      <button v-else type="button" class="btn" @click="writing = {}"><AppIcon name="add" :size="13" /> New entry</button>
    </template>
    <PageTabs v-slot="{ tab }" label="Schedule" :tabs="TABS">
      <RoutineList v-if="tab === 'routines'" @open="routine = $event" />
      <div v-else class="schedule" :class="tab">
        <div ref="calendarBox" class="schedule__list">
          <div v-if="tab === 'week'" class="schedule__week">
            <button type="button" class="icon-btn sm" :title="few ? 'Earlier days' : 'The week before'" :aria-label="few ? 'Earlier days' : 'The week before'" @click="toWeek(addDays(week, -span))"><AppIcon name="chevron-left" :size="15" /></button>
            <button type="button" class="icon-btn sm" :title="few ? 'Later days' : 'The week after'" :aria-label="few ? 'Later days' : 'The week after'" @click="toWeek(addDays(week, span))"><AppIcon name="chevron-right" :size="15" /></button>
            <span>{{ date(week, now) }} to {{ date(addDays(week, span - 1), now) }}</span>
            <button v-if="week !== weekOf(today)" type="button" class="btn quiet" @click="toWeek(today)">Today</button>
          </div>
          <LoadState v-if="runs.error.value" :of="runs" failed="The runs of routines could not be loaded." />
          <LoadState :of="schedule" failed="The events could not be loaded.">
            <p v-for="p in schedule.data.value?.problems" :key="p.account" class="schedule__problem" role="status">
              <AppIcon name="alert" :size="13" />
              <span>{{ p.name || 'Connected calendars' }}: {{ CALENDAR_PROBLEM[p.code] }} <RouterLink class="link" :to="CALENDARS">Settings of the calendars</RouterLink></span>
            </p>
            <WeekView v-if="tab === 'week'" :entries="entries" :from="week" :span="span" :now="now" :chosen="chosen ? eventKey(chosen) : ''" @open="open" @begin="begin" />
            <template v-else>
              <AgendaView :entries="entries" :from="today" :to="agendaEnd" :now="now" :chosen="chosen ? eventKey(chosen) : ''" @open="open" />
              <p v-if="!entries.length && !connected" class="schedule__connect">
                Your meetings can be here too. <RouterLink class="btn sm" :to="CALENDARS">Connect a calendar</RouterLink>
              </p>
              <button v-if="Number.isFinite(next)" type="button" class="btn quiet" @click="showMore">Show more</button>
              <p v-else class="schedule__end">Nothing else until {{ date(addDays(today, KNOWN_DAYS - 1), now) }}.</p>
            </template>
          </LoadState>
        </div>
        <div v-if="chosen" ref="over" class="schedule__side schedule__event" :class="{ left: onTheLeft }">
          <EventDetails :key="eventKey(chosen)" :event="chosen" :calendar="calendar" :now="now" @close="show({})" @edit="editing.run" @changed="schedule.reload()" />
        </div>
        <ForYou v-else-if="tab === 'agenda'" class="schedule__side" :now="now" />
      </div>
    </PageTabs>
    <EntryDialog v-if="writing" v-bind="writing" :calendars="schedule.data.value?.calendars" @close="writing = null" @saved="saved" />
    <RoutineDialog v-if="routine" :routine="routine === 'new' ? undefined : routine" @close="routine = null" />
  </PageFrame>
</template>

<style scoped>
.schedule {
  position: relative;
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
  margin-bottom: 8px;
  font-weight: var(--fw-medium);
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
.schedule__event {
  position: sticky;
  top: 16px;
}
.schedule.week > .schedule__event {
  position: absolute;
  z-index: 3;
  top: 44px;
  right: 8px;
  width: min(320px, calc(100% - 16px));
  border-radius: var(--r-lg);
  box-shadow: var(--sh-pop);
}
.schedule.week > .schedule__event.left {
  right: auto;
  left: 8px;
}
/* What is beside the list comes over it where there is no room. */
@media (max-width: 860px) {
  .schedule.agenda {
    flex-direction: column-reverse;
    align-items: stretch;
  }
  .schedule__side {
    flex: none;
  }
  .schedule.agenda > .schedule__event {
    position: static;
  }
}
</style>
