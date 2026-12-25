<script setup lang="ts">
// Puts something on the schedule or changes an event that is there. Mounted for one
// entry at a time.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { EventPlan, OwnEvent } from '../api/types';
import { fileSource } from '../chat/mentions';
import { askToNotify } from '../lib/notifications';
import { useUnsaved } from '../settings/unsaved';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import FleetField from '../task/FleetField.vue';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import AppSegments from '../ui/AppSegments.vue';
import AppSelect from '../ui/AppSelect.vue';
import DaysField from '../ui/DaysField.vue';
import { useDialogStore } from '../ui/dialog';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { hint } from '../ui/shortcuts';
import { OWN } from './entries';
import { emptyEntry, entryFormOf, eventOf, problemOfEntry, workOf, type EntryForm } from './entryForm';
import { NO_REMINDER, reminders, usualReminder } from './reminders';

const props = defineProps<{
  /** The event that is changed, with what is planned for all of its series; without one, the dialog makes a new entry. */
  event?: OwnEvent;
  plan?: EventPlan;
  /** When a new entry begins. */
  at?: number;
}>();
const emit = defineEmits<{ close: []; saved: [] }>();

const dialog = useDialogStore();
const workspace = useOpenWorkspaceStore();

const start = () => (props.event ? entryFormOf(props.event, props.plan?.remind) : emptyEntry(Date.now(), props.at));
const before = start();
const form = ref<EntryForm>(start());
const changed = computed(() => JSON.stringify(form.value) !== JSON.stringify(before));
const problem = computed(() => problemOfEntry(form.value, Date.now()));
const task = computed(() => form.value.then === 'task');

const THEN = [{ value: 'tell', label: 'Remind me' }, { value: 'task', label: 'Start a task' }] as const;
const OFTEN = [{ value: 0, label: 'Once' }, { value: 1, label: 'Again and again' }];

function setAllDay(on: boolean) {
  form.value.allDay = on;
  form.value.remind = form.value.remind === NO_REMINDER ? NO_REMINDER : usualReminder(on);
}

/** The event once it is saved, so that a second try after half a failure makes no second one. */
const id = ref(props.event?.id);
const saving = useAction(async () => {
  if (task.value) {
    const { path, body } = workOf(form.value);
    return api('POST', inWorkspace(path), body);
  }
  const event = eventOf(form.value, props.event && { form: before, event: props.event });
  const saved = id.value ? await api<OwnEvent>('PUT', `/api/schedule/events/${id.value}`, event) : await api<OwnEvent>('POST', '/api/schedule/events', event);
  id.value = saved.id;
  const { remind, allDay } = form.value;
  if (props.event && remind === before.remind && allDay === before.allDay) return;
  await api('PUT', '/api/schedule/plan', {
    ...props.plan, calendar: OWN, uid: saved.id, workspace: workspace.id, all_day: allDay, remind: remind === NO_REMINDER ? undefined : remind,
  });
}, { failed: 'It was not saved.', inline: true });

async function save() {
  if (problem.value || saving.busy()) return;
  if (!task.value && form.value.remind !== NO_REMINDER) void askToNotify();
  if (!await saving.run()) return;
  emit('saved');
  emit('close');
}
const lost = props.event ? 'The changes to this event are lost.' : 'The new entry is lost.';
useUnsaved(() => changed.value, lost);
const mayLeave = () => !changed.value || dialog.confirm({
  title: 'Leave without saving?', message: lost, confirmLabel: 'Leave', cancelLabel: 'Go on writing', danger: true,
});
async function cancel() {
  if (await mayLeave()) emit('close');
}
function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.defaultPrevented) {
    e.preventDefault();
    void save();
  }
}
</script>

<template>
  <AppDialog open :title="event ? 'Edit the event' : 'New entry'" size="wide" :before-close="mayLeave" @close="emit('close')">
    <div class="entry-form" @keydown="onKeydown">
      <input v-model="form.title" type="text" class="field entry-form__title" aria-label="Title" placeholder="What is it?" autocomplete="off" @keydown.enter="save">

      <div class="entry-form__line">
        <input v-model="form.day" type="date" class="field" :aria-label="form.again ? 'First day' : 'Day'">
        <template v-if="form.allDay && !task">
          <template v-if="!form.again">to <input v-model="form.lastDay" type="date" class="field" aria-label="Last day" :min="form.day"></template>
        </template>
        <template v-else>
          <input v-model="form.from" type="time" class="field" :aria-label="task ? 'Time' : 'From'">
          <template v-if="!task">to <input v-model="form.to" type="time" class="field" aria-label="To"></template>
        </template>
        <label v-if="!task" class="entry-form__check"><input type="checkbox" :checked="form.allDay" @change="setAllDay(($event.target as HTMLInputElement).checked)"> All day</label>
      </div>

      <div class="entry-form__line">
        <AppSelect :model-value="Number(form.again)" :options="OFTEN" aria-label="How often" small @update:model-value="form.again = !!$event" />
        <template v-if="form.again">
          <DaysField v-model="form.days" label="The days on which it takes place" class="entry-form__days" />
          <label v-if="!task" class="entry-form__until">until <input v-model="form.until" type="date" class="field" aria-label="Until" :min="form.day"></label>
        </template>
      </div>

      <div class="entry-form__then">
        <div class="entry-form__line">
          <span class="entry-form__label">What should happen</span>
          <AppSegments v-if="!event" v-model="form.then" label="What should happen" :options="THEN" compact />
          <AppSelect v-if="!task" v-model="form.remind" :options="reminders(form.allDay)" aria-label="When to be reminded" small />
        </div>
        <template v-if="task">
          <MarkdownField v-model="form.prompt" :rows="4" label="What the agent should do" placeholder="Describe the task" :sources="[fileSource]" />
          <div class="entry-form__line"><span class="entry-form__label">Fleet</span><div class="entry-form__fleet"><FleetField v-model="form.fleet" /></div></div>
          <p class="entry-form__note">
            {{ form.again ? 'This is a routine. It makes a new task each time and starts it.' : 'The task is in the backlog until then.' }}
            <template v-if="!form.again && !workspace.state?.automation.autoimplement"> It starts by itself only while “Implement” is on under Automation. It is off now.</template>
          </p>
        </template>
      </div>

      <template v-if="!task">
        <input v-model="form.place" type="text" class="field" aria-label="Place" placeholder="Place, or the address of a call" autocomplete="off">
        <textarea v-model="form.text" class="field" rows="3" aria-label="Notes" placeholder="Notes" />
      </template>
    </div>
    <template #foot>
      <p v-if="saving.error.value" class="entry-form__error" role="alert">{{ saving.error.value }}</p>
      <button type="button" class="btn ghost" @click="cancel">Cancel</button>
      <button type="button" class="btn" :disabled="!!problem || saving.busy() || (!!event && !changed)" :title="problem || hint('submit')" @click="save">
        {{ saving.busy() ? 'Saving…' : event ? 'Save' : task ? (form.again ? 'Add the routine' : 'Add the task') : 'Add the event' }}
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
.entry-form__then:last-child {
  padding-bottom: 0;
  border-bottom: none;
}
.entry-form__label {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
}
.entry-form__fleet {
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
