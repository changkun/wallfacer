<script setup lang="ts">
// Where the person is notified while they do not look, and about what. Reminders are set at
// their events.
import { computed, onActivated } from 'vue';
import AppSwitch from '../ui/AppSwitch.vue';
import type { IconName } from '../ui/icons';
import LoadState from '../ui/LoadState.vue';
import MarkTile from '../ui/MarkTile.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { useAction } from '../ui/action';
import type { Glyph } from '../lib/labels';
import { askToNotify, howToAllow, mayAskToNotify, mayNotify, notificationsRefused, readPermission } from '../lib/notifications';
import DayNotice from './DayNotice.vue';
import { useEnv, type EnvChange } from './env';
import SlackRow from './SlackRow.vue';

const { env, save } = useEnv();
onActivated(() => readPermission()); // Vue ties the function to the first component that it is given for

const NEEDS = [
  { id: 'notify_waiting', label: 'Task needs attention', help: 'A task is waiting, has failed or cannot be merged', icon: 'board' },
  { id: 'notify_failing', label: 'Failing checks', help: 'The checks of a branch fail on GitHub', icon: 'branch' },
  { id: 'notify_production', label: 'Production problem', help: 'The app is down or has a new error', icon: 'alert' },
] as const satisfies { id: keyof EnvChange; label: string; help: string; icon: IconName }[];

const browser = computed<{ glyph: Glyph; state: string; help: string }>(() => {
  const help = 'When Wallfacer is not in focus';
  if (mayNotify.value) return { glyph: 'done', state: 'Allowed', help };
  if (mayAskToNotify.value) return { glyph: 'wait', state: 'Not allowed yet', help };
  if (notificationsRefused.value) return { glyph: 'failed', state: 'Blocked', help: howToAllow() };
  return { glyph: 'cancelled', state: 'Not supported', help };
});

const saving = useAction(async (change: EnvChange, on: boolean) => {
  if (on) await askToNotify();
  await save(change);
}, { failed: 'The setting was not saved.', key: (change) => Object.keys(change)[0] });
const asking = useAction(askToNotify, { failed: 'The browser did not ask for permission.' });
</script>

<template>
  <SettingsCard title="Delivery">
    <div class="row" :class="{ 'row-stacks': mayAskToNotify }">
      <span class="delivery-place">
        <MarkTile name="This browser" icon="window" :size="28" />
        <span class="row-main">
          <span class="row-title">This browser</span>
          <span class="row-help">{{ browser.help }}</span>
        </span>
      </span>
      <span class="row-end delivery-end">
        <span class="delivery-state" role="status"><StateGlyph :glyph="browser.glyph" label="" />{{ browser.state }}</span>
        <button v-if="mayAskToNotify" type="button" class="btn sm" :disabled="asking.busy()" @click="asking.run()">Allow…</button>
      </span>
    </div>
    <SlackRow />
    <div v-if="env.data.value?.shows_notices" class="row">
      <MarkTile name="This computer" icon="computer" :size="28" />
      <span class="row-main">
        <span class="row-title">This computer</span>
        <span class="row-help">When no browser shows them</span>
      </span>
      <span class="row-end delivery-state"><StateGlyph glyph="done" label="" />On</span>
    </div>
  </SettingsCard>
  <LoadState :of="env" failed="The settings could not be loaded.">
    <template #default="{ value }">
      <SettingsCard title="Notify me about">
        <div v-for="need in NEEDS" :key="need.id" class="row">
          <MarkTile :name="need.label" :icon="need.icon" :size="28" />
          <span class="row-main">
            <span class="row-title">{{ need.label }}</span>
            <span class="row-help">{{ need.help }}</span>
          </span>
          <AppSwitch class="row-end" :on="value[need.id]" :label="need.label" hide-label :busy="saving.busy(need.id)" @change="saving.run({ [need.id]: $event }, $event)" />
        </div>
        <DayNotice :day="value.notify_day" :busy="saving.busy('notify_day')" @change="saving.run({ notify_day: $event }, !!$event.at)" />
      </SettingsCard>
    </template>
  </LoadState>
</template>

<style scoped src="./delivery.css"></style>
