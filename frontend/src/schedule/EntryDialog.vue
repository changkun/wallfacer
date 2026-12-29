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
import AppSegments from '../ui/AppSegments.vue';
import AppSelect from '../ui/AppSelect.vue';
import DaysField from '../ui/DaysField.vue';
import { useDialogStore } from '../ui/dialog';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { hint } from '../ui/shortcuts';
import CalendarField from './CalendarField.vue';
import { newName, saveEvent, usualCalendar } from './changes';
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
  <AppDialog open :title="event ? 'Edit event' : task ? 'New task' : 'New event'" size="wide" :before-close="mayLeave" @close="emit('close')">
    <div class="entry-form" @keydown="onKeydown">
      <AppSegments v-if="!event" v-model="form.kind" class="entry-form__kind" label="Type" :options="KINDS" compact />
      <input v-model="form.title" type="text" class="field entry-form__title" aria-label="Title" placeholder="Title" autocomplete="off" @keydown.enter="save">

      <div class="entry-form__line">
        <input :value="form.day" type="date" class="field" :aria-label="form.again ? 'First day' : 'Day'" :disabled="event?.other_repeat" @input="begin({ day: valueOf($event) })">
        <template v-if="form.allDay && !task">
          <template v-if="!form.again">to <input v-model="form.lastDay" type="date" class="field" aria-label="Last day" :min="form.day"></template>
        </template>
        <template v-else>
          <input :value="form.from" type="time" class="field" :aria-label="task ? 'Time' : 'From'" @input="begin({ from: valueOf($event) })">
          <template v-if="!task">to <input v-model="form.to" type="time" class="field" aria-label="To"><template v-if="endsLater(form)"> on {{ date(endOf(form)) }}</template></template>
        </template>
        <label v-if="!task" class="entry-form__check"><input type="checkbox" :checked="form.allDay" :disabled="event?.other_repeat" @change="setAllDay(($event.target as HTMLInputElement).checked)"> All day</label>
      </div>

      <p v-if="event?.occurrence" class="entry-form__note">Changes this event only, not the series</p>
      <p v-else-if="event?.other_repeat" class="entry-form__note">Change the date in the calendar it is from</p>
      <div v-else class="entry-form__line">
        <AppSelect :model-value="Number(form.again)" :options="OFTEN" aria-label="Repeat" small @update:model-value="form.again = !!$event" />
        <template v-if="form.again">
          <DaysField v-model="form.days" label="Days" class="entry-form__days" />
          <label v-if="!task" class="entry-form__until">until <input v-model="form.until" type="date" class="field" aria-label="Until" :min="form.day"></label>
        </template>
      </div>

      <template v-if="task">
        <MarkdownField v-model="form.prompt" :rows="4" label="Prompt" placeholder="Describe the task" :sources="[fileSource, taskTexts]" />
        <div class="entry-form__line"><span class="entry-form__label">Workflow</span><div class="entry-form__workflow"><WorkflowField v-model="form.workflow" /></div></div>
      </template>
      <template v-else>
        <section v-if="!over" class="entry-form__then" aria-label="Automations">
          <div class="entry-form__line">
            <span class="entry-form__remind">Reminder</span>
            <AppSelect v-model="form.remind" :options="reminders(form.allDay)" aria-label="Reminder" small />
          </div>
          <PlanSteps in-form :steps="form.steps" @change="Object.assign(form.steps, $event)" />
        </section>
        <CalendarField v-if="!event" v-model="form.calendar" :calendars="calendars ?? []" :day="form.day" />
        <input v-model="form.place" type="text" class="field" aria-label="Location" placeholder="Location or meeting link" autocomplete="off">
        <textarea v-model="form.text" class="field" rows="3" aria-label="Notes" placeholder="Notes" />
      </template>
    </div>
    <template #foot>
      <p v-if="saving.error.value" class="entry-form__error" role="alert">{{ saving.error.value }}</p>
      <button type="button" class="btn" :disabled="!!problem || saving.busy() || (!!event && !changed)" :title="problem || hint('submit')" @click="save">
        {{ saving.busy() ? 'Saving…' : event ? 'Save' : task ? (form.again ? 'Add routine' : 'Add task') : 'Add event' }}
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
.entry-form__line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  color: var(--ink-2);
}
.entry-form__line .field {
  width: auto;
}
.entry-form__check,
.entry-form__until {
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
.entry-form__then {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px 0;
  border-block: 1px solid var(--rule);
}
.entry-form__kind {
  align-self: flex-start;
}
.entry-form__remind {
  color: var(--ink);
}
.entry-form__label {
  margin: 0;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
}
.entry-form__workflow {
  flex: 0 1 240px;
}
.entry-form__note {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.entry-form__error {
  flex: 1 1 200px;
  margin: 0;
  color: var(--err-ink);
}
</style>
