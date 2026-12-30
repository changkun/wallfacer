<script setup lang="ts">
// Automations at an event. A choice is saved at once, for this event or for
// each of its series.
import { computed, ref } from 'vue';
import type { EventPlan, PlannedEvent } from '../api/types';
import { t, tn } from '../i18n';
import { askToNotify, notificationsRefused } from '../lib/notifications';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import AppSegments from '../ui/AppSegments.vue';
import AppSelect from '../ui/AppSelect.vue';
import PlanSteps, { type Steps } from './PlanSteps.vue';
import { NO_REMINDER, reminders } from './reminders';

const props = defineProps<{
  event: PlannedEvent;
  /** Whether its task has started. What is planned for that is then only for others of its series. */
  started?: boolean;
}>();
const emit = defineEmits<{ saved: [] }>();

const workspace = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();

const plan = computed(() => props.event.plan);
// A plan for one alone was made on purpose, so that is what is changed first.
const reach = ref<'all' | 'one'>(plan.value?.occurrence ? 'one' : 'all');
const REACH = [{ value: 'all', label: t('Series') }, { value: 'one', label: t('Event', { as: 'of a series' }) }] as const;

const remind = computed(() => plan.value?.remind ?? NO_REMINDER);
const choices = computed(() => {
  const usual = reminders(!!props.event.all_day);
  return usual.some((c) => c.value === remind.value) ? usual : [...usual, { value: remind.value, label: tn(remind.value, '{0} minute before', '{0} minutes before') }];
});
const elsewhere = computed(() => (plan.value && plan.value.workspace !== workspace.id
  ? workspaces.workspaces.find((w) => w.id === plan.value!.workspace)?.name : ''));

const saving = useAction(async (change: Partial<EventPlan>) => {
  const { calendar, uid, occurrence, all_day } = props.event;
  await call('PUT /api/schedule/plan', { body: {
    ...plan.value, calendar, uid, occurrence: reach.value === 'one' ? occurrence : undefined, workspace: workspace.id, all_day, ...change,
  } });
  emit('saved');
}, { failed: t('The automations were not saved.') });

function setReminder(minutes: number) {
  if (minutes !== NO_REMINDER) void askToNotify();
  void saving.run({ remind: minutes === NO_REMINDER ? undefined : minutes });
}
function setSteps(change: Steps) {
  if (Object.values(change).some(Boolean)) void askToNotify(); // The person is told when each is there.
  void saving.run(change);
}
</script>

<template>
  <section class="plan-field" aria-label="Automation">
    <div class="plan-field__row">
      <h3 class="plan-field__title">Automation</h3>
      <AppSegments v-if="event.occurrence" v-model="reach" label="Apply to" :options="REACH" compact />
    </div>
    <p v-if="elsewhere" class="plan-field__note">Set up in workspace {{ elsewhere }}. A change moves it to this workspace.</p>
    <PlanSteps :steps="plan ?? {}" :without-task="started && !(event.occurrence && reach === 'all')" :busy="saving.busy()" @change="setSteps">
      <div class="plan-field__row">
        <span>Reminder</span>
        <AppSelect :model-value="remind" :options="choices" aria-label="Reminder" small :disabled="saving.busy()" @update:model-value="setReminder" />
      </div>
      <p v-if="plan?.remind !== undefined && notificationsRefused" class="plan-field__note">
        Notifications are blocked in this browser. <RouterLink class="link" to="/settings?tab=notifications">Settings</RouterLink>
      </p>
    </PlanSteps>
  </section>
</template>

<style scoped>
.plan-field__title {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.plan-field__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: var(--h-control);
}
/* The arrow of the list ends where the switches do. */
.plan-field__row > :deep(.app-select) {
  margin-right: -6px;
}
.plan-field__note {
  margin: 0 0 4px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
