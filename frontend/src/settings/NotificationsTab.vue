<script setup lang="ts">
// What the person is told while they do not look, and whether this browser may
// show it. Reminders are set at their events.
import { onActivated } from 'vue';
import AppSwitch from '../ui/AppSwitch.vue';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import { useAction } from '../ui/action';
import { askToNotify, mayAskToNotify, mayNotify, notificationsRefused, readPermission } from '../lib/notifications';
import { useEnv } from './env';

const { env, save } = useEnv();
onActivated(() => readPermission()); // Vue ties the function to the first component that it is given for

const NEEDS = [
  { id: 'notify_waiting', label: 'Work needs you', help: 'A task waits for you or has failed, or accepted work cannot land.' },
  { id: 'notify_failing', label: 'A branch fails', help: 'The checks on GitHub begin to fail on a branch that work lands on.' },
] as const;
type Need = (typeof NEEDS)[number]['id'];

const saving = useAction(async (id: Need, on: boolean) => {
  if (on) await askToNotify();
  await save({ [id]: on });
}, { failed: 'The switch was not changed.', key: (id) => id });
const asking = useAction(askToNotify, { failed: 'The browser did not ask.' });
</script>

<template>
  <LoadState :of="env" failed="The settings could not be loaded.">
    <template #default="{ value }">
      <SettingsCard title="Tell me when">
        <div v-for="need in NEEDS" :key="need.id" class="row">
          <span class="row-main">
            <span class="row-title">{{ need.label }}</span>
            <span class="row-help">{{ need.help }}</span>
          </span>
          <AppSwitch class="row-end" :on="value[need.id]" :label="need.label" hide-label :busy="saving.busy(need.id)" @change="saving.run(need.id, $event)" />
        </div>
      </SettingsCard>
    </template>
  </LoadState>
  <SettingsCard title="Where">
    <div class="row">
      <span class="row-main">
        <span class="row-title">This browser</span>
        <span v-if="mayNotify" class="row-help">Shows notifications while you look at something else.</span>
        <span v-else-if="notificationsRefused" class="row-help">Does not show notifications of Wallfacer. You can allow them in its settings for this page.</span>
        <span v-else-if="mayAskToNotify" class="row-help">Has not been allowed to show notifications yet.</span>
        <span v-else class="row-help">Has no notifications.</span>
      </span>
      <span v-if="mayAskToNotify" class="row-end">
        <button type="button" class="btn quiet" :disabled="asking.busy()" @click="asking.run()">Allow…</button>
      </span>
    </div>
    <div class="row">
      <span class="row-main">
        <span class="row-title">This computer</span>
        <span class="row-help">Shows them by itself while no browser does, on macOS and Linux.</span>
      </span>
    </div>
  </SettingsCard>
</template>
