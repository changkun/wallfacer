<script setup lang="ts">
// Puts something on the schedule or changes an event that is there. Mounted for one
// entry at a time.
import { computed, ref } from 'vue';
import type { Calendar, EditableEvent, EventPlan } from '../api/types';
import { fileSource } from '../chat/mentions';
import { date } from '../lib/format';
import { taskTexts } from '../task/readyTexts';
import { askToNotify } from '../lib/notifications';
import { useUnsaved } from '../settings/unsaved';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import WorkflowField from '../task/WorkflowField.vue';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import AppIcon from '../ui/AppIcon.vue';
import AppSegments from '../ui/AppSegments.vue';
import AppSelect from '../ui/AppSelect.vue';
import DaysField from '../ui/DaysField.vue';
import { useDialogStore } from '../ui/dialog';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { hint } from '../ui/shortcuts';
import CalendarField from './CalendarField.vue';
import { newName, saveEvent, usualCalendar, writable } from './changes';
import { OWN } from './entries';
import { emptyEntry, endOf, endsLater, entryFormOf, eventOf, firstTime, isOver, planOf, problemOfEntry, routineOf, startingAt, taskOf, type EntryForm, type Start } from './entryForm';
import PlanSteps from './PlanSteps.vue';
import { NO_REMINDER, reminders, usualReminder } from './reminders';

const props = defineProps<{
  /** The event that is changed, with what is planned for it or all of its series; without one, the dialog makes a new entry. */
  event?: EditableEvent;
  plan?: EventPlan;
  /** When a new entry begins. */
  at?: number;
  /** Those into which it can go, among others. */
  calendars?: Calendar[];
}>();
const emit = defineEmits<{
  close: [];
  /** With when it takes place at first, and the event, unless it is a task or a routine. */
  saved: [at: number, event?: EditableEvent];
}>();

const dialog = useDialogStore();
const workspace = useOpenWorkspaceStore();

const start = () => (props.event ? entryFormOf(props.event, props.plan) : emptyEntry(Date.now(), props.at, usualCalendar(props.calendars ?? [])));
const before = start();
const form = ref<EntryForm>(start());
/** Of a new entry only what was written can be lost. */
const written = ({ title, prompt, place, text, steps }: EntryForm) => [title, prompt, place, text, steps.task].some((t) => t?.trim());
const changed = computed(() => (props.event ? JSON.stringify(form.value) !== JSON.stringify(before) : written(form.value)));
const problem = computed(() => problemOfEntry(form.value, Date.now()));
const task = computed(() => form.value.kind === 'task');
/** It has no first day: the first run is on the next of its days. */
const routine = computed(() => task.value && form.value.again);
const title = computed(() => {
  if (props.event) return props.event.occurrence ? 'Edit this event' : 'Edit event';
  if (routine.value) return 'New routine';
  return task.value ? 'New task' : 'New event';
});
const over = computed(() => !task.value && isOver(form.value, Date.now()));

const KINDS = [{ value: 'event', label: 'Event' }, { value: 'task', label: 'Task' }] as const;
const OFTEN = [{ value: 0, label: 'Does not repeat' }, { value: 1, label: 'Repeats' }];

const last: Start = { day: before.day, from: before.from };
function begin(now: Partial<Start>) {
  form.value = startingAt(form.value, last, now);
  if (now.day) last.day = now.day;
  if (now.from) last.from = now.from;
}
function setAllDay(on: boolean) {
  form.value.allDay = on;
  form.value.remind = form.value.remind === NO_REMINDER ? NO_REMINDER : usualReminder(on);
}

const valueOf = (e: Event) => (e.target as HTMLInputElement).value;

/** What Wallfacer does at the event. It is there from the start only when something is on. */
const steps = ref(Object.values(before.steps).some(Boolean));
const on = computed(() => {
  const count = Object.values(form.value.steps).filter((step) => step !== undefined && step !== false).length;
  return count ? `${count} on` : 'None';
});

const planned = (of: EntryForm) => JSON.stringify([planOf(of), of.allDay]);

/** The event once it is saved, so that a second try after half a failure makes no second one. */
const there = ref(props.event);
const name = newName();
const saving = useAction(async () => {
  if (task.value) return form.value.again ? call('POST /routines', { body: routineOf(form.value) }) : call('POST /tasks', { body: taskOf(form.value) });
  const event = eventOf(form.value, props.event && { form: before, event: props.event });
  const { calendar = OWN, uid = '', occurrence } = there.value = await saveEvent(event, name, there.value);
  if (over.value || (props.event && planned(form.value) === planned(before))) return;
  await call('PUT /api/schedule/plan', { body: { ...props.plan, ...planOf(form.value), calendar, uid, occurrence, workspace: workspace.id, all_day: form.value.allDay } });
}, { failed: 'Not saved.', inline: true });

async function save() {
  if (problem.value || saving.busy()) return;
  if (!task.value && !over.value && Object.values(planOf(form.value)).some((v) => v !== undefined && v !== false)) void askToNotify();
  if (!await saving.run()) return;
  emit('saved', firstTime(form.value, Date.now()), there.value);
  emit('close');
}
const lost = props.event ? 'Your changes to this event will be lost.' : 'This new entry will be lost.';
useUnsaved(() => changed.value, lost);
const mayLeave = () => !changed.value || dialog.confirm({
  title: 'Discard changes?', message: lost, confirmLabel: 'Discard', cancelLabel: 'Keep editing', danger: true,
});
function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.defaultPrevented) {
    e.preventDefault();
    void save();
  }
}
</script>

<template>
  <AppDialog open :title="title" size="wide" :before-close="mayLeave" @close="emit('close')">
    <div class="entry-form" @keydown="onKeydown">
      <input v-model="form.title" type="text" class="field entry-form__title" aria-label="Title" placeholder="Title" autocomplete="off" @keydown.enter="save">
      <AppSegments v-if="!event" v-model="form.kind" class="entry-form__kind" label="Type" :options="KINDS" compact />
      <MarkdownField v-if="task" v-model="form.prompt" :rows="4" label="Prompt" placeholder="Describe the task" :sources="[fileSource, taskTexts]" />

      <div class="entry-form__row">
        <span>{{ task ? 'Starts' : 'When' }}</span>
        <div>
          <input v-if="!routine" :value="form.day" type="date" class="field" :aria-label="form.again ? 'First day' : 'Day'" :disabled="event?.other_repeat" @input="begin({ day: valueOf($event) })">
          <span v-if="!form.allDay || task" class="entry-form__times">
            <input :value="form.from" type="time" class="field" :aria-label="task ? 'Time' : 'From'" @input="begin({ from: valueOf($event) })">
            <template v-if="!task">to <input v-model="form.to" type="time" class="field" aria-label="To"></template>
          </span>
          <span v-else-if="!form.again" class="entry-form__times">to <input v-model="form.lastDay" type="date" class="field" aria-label="Last day" :min="form.day"></span>
          <span v-if="endsLater(form) && !task">on {{ date(endOf(form)) }}</span>
          <label v-if="!task" class="entry-form__check"><input type="checkbox" :checked="form.allDay" :disabled="event?.other_repeat" @change="setAllDay(($event.target as HTMLInputElement).checked)"> <span>All day</span></label>
          <p v-if="event?.other_repeat" class="entry-form__note">Change the date in the calendar it is from</p>
        </div>
      </div>
      <div v-if="!event?.occurrence && !event?.other_repeat" class="entry-form__row">
        <span>Repeat</span>
        <div>
          <AppSelect :model-value="Number(form.again)" :options="OFTEN" aria-label="Repeat" small @update:model-value="form.again = !!$event" />
          <template v-if="form.again">
            <DaysField v-model="form.days" label="Days" class="entry-form__days" />
            <label v-if="!task" class="entry-form__times">until <input v-model="form.until" type="date" class="field" aria-label="Until" :min="form.day"></label>
          </template>
        </div>
      </div>

      <div v-if="task" class="entry-form__row"><span>Workflow</span><div><div class="entry-form__workflow"><WorkflowField v-model="form.workflow" /></div></div></div>
      <template v-else>
        <div class="entry-form__row"><span>Location</span><div><input v-model="form.place" type="text" class="field" aria-label="Location" placeholder="Place or link" autocomplete="off"></div></div>
        <div class="entry-form__row"><span>Notes</span><div><textarea v-model="form.text" class="field" rows="2" aria-label="Notes" /></div></div>
        <div v-if="!event && writable(calendars ?? []).length > 1" class="entry-form__row"><span>Calendar</span><CalendarField v-model="form.calendar" :calendars="calendars ?? []" :day="form.day" /></div>
        <template v-if="!over">
          <div class="entry-form__row"><span>Reminder</span><div><AppSelect v-model="form.remind" :options="reminders(form.allDay)" aria-label="Reminder" small /></div></div>
          <div class="entry-form__row">
            <span>Automations</span>
            <div>
              <button type="button" class="btn quiet at-edge" :aria-label="`Automations: ${on}`" :aria-expanded="steps" @click="steps = !steps">{{ on }} <AppIcon :name="steps ? 'chevron-up' : 'chevron-down'" :size="12" /></button>
              <PlanSteps v-if="steps" class="entry-form__steps" in-form :steps="form.steps" @change="Object.assign(form.steps, $event)" />
            </div>
          </div>
        </template>
      </template>
    </div>
    <template #foot>
      <p v-if="saving.error.value" class="entry-form__error" role="alert">{{ saving.error.value }}</p>
      <button type="button" class="btn" :disabled="!!problem || saving.busy() || (!!event && !changed)" :title="problem || hint('submit')" @click="save">
        {{ saving.busy() ? 'Saving…' : event ? 'Save' : routine ? 'Add routine' : task ? 'Add task' : 'Add event' }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.entry-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding-top: 3px;
  font-size: var(--fs-base);
}
.entry-form__title {
  font-size: var(--fs-md);
}
.entry-form__kind {
  align-self: flex-start;
}
.entry-form__row {
  display: grid;
  grid-template-columns: 88px minmax(0, 1fr);
  gap: 12px;
  color: var(--ink-2);
}
/* As high as a field, so that the name is on one line with it. */
.entry-form__row > span {
  line-height: var(--h-control);
}
.entry-form__row > div {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  min-height: var(--h-control);
}
.entry-form__row :is(input[type='date'], input[type='time']) {
  width: auto;
}
/* A time does not stay behind without the other one. */
.entry-form__times {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.entry-form__check {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.entry-form__check > input {
  margin: 0;
}
.entry-form__days {
  flex: 0 1 250px;
}
.entry-form__steps {
  flex: 1 0 100%;
}
.entry-form__workflow {
  flex: 0 1 240px;
}
.entry-form__note {
  flex: 1 0 100%;
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.entry-form__error {
  flex: 1 1 200px;
  margin: 0;
  color: var(--err-ink);
}
@media (max-width: 560px) {
  .entry-form__row {
    grid-template-columns: 78px minmax(0, 1fr);
    gap: 8px;
  }
}
</style>
