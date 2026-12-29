<script setup lang="ts">
// Puts something on the schedule or changes an event that is there: a title, when, and one
// line of options, as in the window of a new task. Mounted for one entry at a time.
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue';
import type { Calendar, EditableEvent, EventPlan } from '../api/types';
import { fileSource } from '../chat/mentions';
import { taskTexts } from '../task/readyTexts';
import { askToNotify } from '../lib/notifications';
import { useMedia } from '../lib/useSize';
import { useUnsaved } from '../settings/unsaved';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import OptionLine from '../task/OptionLine.vue';
import WorkflowField from '../task/WorkflowField.vue';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import AppSegments from '../ui/AppSegments.vue';
import AppSelect from '../ui/AppSelect.vue';
import { useDialogStore } from '../ui/dialog';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { hint, isSubmit } from '../ui/shortcuts';
import TitleField from '../ui/TitleField.vue';
import AutomationField from './AutomationField.vue';
import CalendarField from './CalendarField.vue';
import { newName, saveEvent, usualCalendar, writable } from './changes';
import { OWN } from './entries';
import { emptyEntry, entryFormOf, eventOf, firstTime, isOver, planOf, problemOfEntry, routineOf, taskOf, type EntryForm } from './entryForm';
import { useEntryOptions, type EntryOption } from './entryOptions';
import EntryWhen from './EntryWhen.vue';
import RepeatField from './RepeatField.vue';
import { NO_REMINDER, reminders, shortReminder } from './reminders';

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
  if (props.event) return !props.event.occurrence && (props.event.repeat || props.event.other_repeat) ? 'Edit series' : 'Edit event';
  if (routine.value) return 'New routine';
  return task.value ? 'New task' : 'New event';
});
const over = computed(() => !task.value && isOver(form.value, Date.now()));

const KINDS = [{ value: 'event', label: 'Event' }, { value: 'task', label: 'Task' }] as const;

const options = useEntryOptions(() => ({ place: !!form.value.place, text: !!form.value.text }), () => !task.value);
const fields = { place: useTemplateRef<HTMLInputElement>('place'), text: useTemplateRef<HTMLTextAreaElement>('text') };
for (const id of Object.keys(fields) as EntryOption[]) watch(() => options.open[id], (open) => { if (open) void nextTick(() => fields[id].value?.focus()); });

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
const mayLeave = () => !changed.value || dialog.discard(lost);
function onKeydown(e: KeyboardEvent) {
  if (!isSubmit(e)) return;
  e.preventDefault();
  void save();
}
/** On a phone it is a sheet at the foot, near the thumb, as the window of a new task. */
const phone = useMedia('(max-width: 720px)');
</script>

<template>
  <AppDialog open :title="title" :size="phone ? 'small' : 'wide'" :before-close="mayLeave" @close="emit('close')">
    <template v-if="!event" #head-actions><AppSegments v-model="form.kind" label="Type" :options="KINDS" compact /></template>
    <div class="entry-form" @keydown="onKeydown">
      <TitleField v-model="form.title" label="Title" @keydown.enter="save" />
      <MarkdownField v-if="task" v-model="form.prompt" bare :rows="4" label="Prompt" placeholder="Describe the task" :sources="[fileSource, taskTexts]" />
      <EntryWhen v-model="form" :fixed="event?.other_repeat" />
      <MarkdownField v-if="!task && !over && form.steps.task !== undefined" v-model="form.steps.task" :rows="3" label="Prompt" placeholder="Describe the task" :sources="[fileSource, taskTexts]" />
      <input v-if="options.shows('place')" ref="place" v-model="form.place" type="text" class="field" aria-label="Location" placeholder="Place or link" autocomplete="off" @blur="options.open.place = false">
      <textarea v-if="options.shows('text')" ref="text" v-model="form.text" class="field" rows="3" aria-label="Description" placeholder="Description" @blur="options.open.text = false" />
      <OptionLine :options="options.line">
        <AutomationField v-if="!task && !over" v-model="form.steps" />
        <AppSelect v-if="!task && !over" v-model="form.remind" :options="reminders(form.allDay)" :text="form.remind === NO_REMINDER ? 'Reminder' : phone ? shortReminder(form.remind) : undefined" aria-label="Reminder" title="Reminder" inline icon="bell" :usual="form.remind === NO_REMINDER" />
        <RepeatField v-if="!event?.occurrence && !event?.other_repeat" v-model:again="form.again" v-model:days="form.days" v-model:until="form.until" :from="task ? undefined : form.day" />
        <WorkflowField v-if="task" v-model="form.workflow" inline />
        <CalendarField v-else-if="!event && writable(calendars ?? []).length > 1" v-model="form.calendar" :calendars="calendars ?? []" :day="form.day" />
      </OptionLine>
    </div>
    <template #foot>
      <p v-if="saving.error.value" class="entry-form__error" role="alert">{{ saving.error.value }}</p>
      <button type="button" class="btn" :disabled="!!problem || saving.busy() || (!!event && !changed)" :title="problem || hint('submit')" @click="save">
        {{ saving.busy() ? 'Saving…' : event ? 'Save' : 'Add' }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.entry-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
  font-size: var(--fs-base);
}
.entry-form__error {
  flex: 1 1 200px;
  margin: 0;
  color: var(--err-ink);
}
</style>
