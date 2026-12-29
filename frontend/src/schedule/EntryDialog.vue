<script setup lang="ts">
// Puts something on the schedule or changes an event that is there. An event has a title,
// and a row for each thing that is set; work is written in the form of a new task. Both are one sheet
// (styles/sheet.css). Mounted for one entry at a time.
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue';
import type { Calendar, EditableEvent, EventPlan } from '../api/types';
import { fileSource } from '../chat/mentions';
import { taskTexts } from '../task/readyTexts';
import { askToNotify } from '../lib/notifications';
import { useProjectsStore } from '../projects/projects';
import { useUnsaved } from '../settings/unsaved';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import BeginButton from '../task/BeginButton.vue';
import OptionRows from '../task/OptionRows.vue';
import TaskForm from '../task/TaskForm.vue';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import AppMenu from '../ui/AppMenu.vue';
import AppSegments from '../ui/AppSegments.vue';
import AppSelect from '../ui/AppSelect.vue';
import { useDialogStore } from '../ui/dialog';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { isSubmit } from '../ui/shortcuts';
import SubmitButton from '../ui/SubmitButton.vue';
import TitleField from '../ui/TitleField.vue';
import AutomationField from './AutomationField.vue';
import CalendarField from './CalendarField.vue';
import { newName, saveEvent, usualCalendar, writable } from './changes';
import { OWN } from './entries';
import { emptyEntry, entryFormOf, eventOf, firstTime, isOver, planOf, problemOfEntry, type EntryForm } from './entryForm';
import { useEntryOptions, type EntryOption } from './entryOptions';
import EntryWhen from './EntryWhen.vue';
import RepeatField from './RepeatField.vue';
import { reminders } from './reminders';
import { addWork, eventOfWork, isWritten, newWork, problemOfWork, workOf } from './work';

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
const work = ref(newWork(before, useProjectsStore().forNew));
const kind = ref<'event' | 'task'>('event');
const task = computed(() => kind.value === 'task');
watch(task, (is) => {
  if (is) work.value = workOf(form.value, work.value);
  else form.value = eventOfWork(work.value, form.value);
}, { flush: 'sync' });
const workFields = useTemplateRef<InstanceType<typeof TaskForm>>('work');

/** Of a new entry only what was written can be lost. */
const written = ({ title, place, text, steps }: EntryForm) => [title, place, text, steps.task].some((t) => t?.trim());
const changed = computed(() => (props.event ? JSON.stringify(form.value) !== JSON.stringify(before) : written(form.value) || isWritten(work.value)));
const problem = computed(() => (task.value ? problemOfWork(work.value, Date.now()) || workFields.value?.problem || '' : problemOfEntry(form.value, Date.now())));
const routine = computed(() => task.value && work.value.begin === 'repeat');
const title = computed(() => {
  if (props.event) return !props.event.occurrence && (props.event.repeat || props.event.other_repeat) ? 'Edit series' : 'Edit event';
  if (routine.value) return 'New routine';
  return task.value ? 'New task' : 'New event';
});
const over = computed(() => isOver(form.value, Date.now()));

const KINDS = [{ value: 'event', label: 'Event' }, { value: 'task', label: 'Task' }] as const;

const options = useEntryOptions(() => ({ place: !!form.value.place, text: !!form.value.text }));
const fields = { place: useTemplateRef<HTMLInputElement>('place'), text: useTemplateRef<HTMLTextAreaElement>('text') };
for (const id of Object.keys(fields) as EntryOption[]) watch(() => options.open[id], (open) => { if (open) void nextTick(() => fields[id].value?.focus()); });

const planned = (of: EntryForm) => JSON.stringify([planOf(of), of.allDay]);

/** The event once it is saved, so that a second try after half a failure makes no second one. */
const there = ref(props.event);
const name = newName();
async function putEvent(): Promise<number> {
  const event = eventOf(form.value, props.event && { form: before, event: props.event });
  const { calendar = OWN, uid = '', occurrence } = there.value = await saveEvent(event, name, there.value);
  if (!over.value && !(props.event && planned(form.value) === planned(before))) {
    await call('PUT /api/schedule/plan', { body: { ...props.plan, ...planOf(form.value), calendar, uid, occurrence, workspace: workspace.id, all_day: form.value.allDay } });
  }
  return firstTime(form.value);
}
let first = 0;
const saving = useAction(async () => { first = await (task.value ? addWork(work.value) : putEvent()); }, { failed: 'Not saved.', inline: true });

async function save() {
  if (problem.value || saving.busy()) return;
  if (!task.value && !over.value && Object.values(planOf(form.value)).some((v) => v !== undefined && v !== false)) void askToNotify();
  if (!await saving.run()) return;
  emit('saved', first, there.value);
  emit('close');
}
const lost = props.event ? 'Your changes to this event will be lost.' : 'This new entry will be lost.';
useUnsaved(() => changed.value, lost);
const mayLeave = () => !changed.value || dialog.discard(lost);
function onKeydown(e: KeyboardEvent) {
  if (!isSubmit(e)) return;
  e.preventDefault();
  void save();
}
</script>

<template>
  <AppDialog open :title="title" size="wide" sheet paper :before-close="mayLeave" @close="emit('close')">
    <template v-if="!event" #head-actions><AppSegments v-model="kind" label="Type" :options="KINDS" compact /></template>
    <TaskForm v-if="task" ref="work" v-model="work" timed @submit="save">
      <template #error><p class="sheet-error" role="alert">{{ saving.error.value }}</p></template>
      <template #send><BeginButton :problem="problem" :busy="saving.busy()" @click="save" /></template>
    </TaskForm>
    <div v-else class="entry-form" @keydown="onKeydown">
      <TitleField v-model="form.title" label="Title" @keydown.enter="save" />
      <OptionRows>
        <EntryWhen v-model="form" :fixed="event?.other_repeat" />
        <RepeatField v-if="!event?.occurrence && !event?.other_repeat" v-model:again="form.again" v-model:days="form.days" v-model:until="form.until" :from="form.day" />
        <label v-if="options.shows('place')" class="option"><span class="option__name">Location</span>
          <input ref="place" v-model="form.place" type="text" class="field option__value" aria-label="Location" placeholder="Place or link" autocomplete="off" @blur="options.open.place = false"></label>
        <CalendarField v-if="!event && writable(calendars ?? []).length > 1" v-model="form.calendar" :calendars="calendars ?? []" :day="form.day" />
        <AppSelect v-if="!over" v-model="form.remind" :options="reminders(form.allDay)" aria-label="Reminder" row />
        <AutomationField v-if="!over" v-model="form.steps" />
        <div v-if="!over && form.steps.task !== undefined" class="option option--lines"><span class="option__name" aria-hidden="true">Prompt</span>
          <MarkdownField v-model="form.steps.task" class="option__value" plain :rows="2" label="Prompt" placeholder="Describe the task" :sources="[fileSource, taskTexts]" /></div>
        <label v-if="options.shows('text')" class="option option--lines"><span class="option__name">Description</span>
          <textarea ref="text" v-model="form.text" class="field option__value entry-form__text" rows="3" aria-label="Description" placeholder="Description" @blur="options.open.text = false" /></label>
      </OptionRows>
      <p class="sheet-error" role="alert">{{ saving.error.value }}</p>
      <div class="sheet-bar">
        <AppMenu v-if="options.more.length" :items="options.more" label="Add option" icon="add" align="start" @select="options.open[$event] = true" />
        <span class="sheet-bar__room" />
        <SubmitButton :problem="problem" :disabled="saving.busy() || (!!event && !changed)" @click="save">{{ saving.busy() ? 'Saving…' : event ? 'Save' : 'Add' }}</SubmitButton>
      </div>
    </div>
  </AppDialog>
</template>

<style scoped>
.entry-form {
  flex: 1;
  display: flex;
  flex-direction: column;
  font-size: var(--fs-base);
}
.entry-form > .title-field {
  margin-bottom: -4px;
}
.entry-form__text {
  padding-block: calc((var(--h-control) - 1.5em) / 2) !important;
  line-height: 1.5;
  resize: none;
}
</style>
