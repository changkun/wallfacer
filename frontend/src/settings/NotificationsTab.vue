<script setup lang="ts">
// Where the person is notified while they do not look, and about what. Reminders are set at
// their events.
import { computed, onActivated } from 'vue';
import { t } from '../i18n';
import AppIcon from '../ui/AppIcon.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import { useAction } from '../ui/action';
import { askToNotify, howToAllow, mayAskToNotify, mayNotify, notificationsRefused, readPermission } from '../lib/notifications';
import DayNotice from './DayNotice.vue';
import { useEnv, type EnvChange } from './env';
import SlackRow from './SlackRow.vue';

const { env, save } = useEnv();
onActivated(() => readPermission()); // Vue ties the function to the first component that it is given for

const NEEDS = [
  { id: 'notify_waiting', label: t('Waiting'), name: t('Tasks waiting for you') },
  { id: 'notify_failing', label: t('Checks'), name: t('Failing checks on GitHub') },
  { id: 'notify_production', label: t('Errors'), name: t('Errors and outages in production') },
] as const satisfies { id: keyof EnvChange; label: string; name: string }[];

const browser = computed(() => {
  if (mayNotify.value) return { look: 'state-ok', label: t('Allowed') };
  if (mayAskToNotify.value) return { look: 'state-neutral', label: t('Not allowed') };
  return notificationsRefused.value ? { look: 'state-err', label: t('Blocked', { as: 'by the browser' }) } : { look: 'state-neutral', label: t('Not supported') };
});

const saving = useAction(async (change: EnvChange, on: boolean) => {
  if (on) await askToNotify();
  await save(change);
}, { failed: t('The setting was not saved.'), key: (change) => Object.keys(change)[0] });
const asking = useAction(askToNotify, { failed: t('The browser did not ask for permission.') });
</script>

<template>
  <SettingsCard title="Delivery">
    <div class="row">
      <AppIcon class="notice-icon" name="window" :size="18" />
      <span class="row-main">
        <span class="row-title">Browser</span>
        <span v-if="notificationsRefused" class="row-help">{{ howToAllow() }}</span>
      </span>
      <span class="row-end">
        <span class="state" :class="browser.look" role="status">{{ browser.label }}</span>
        <button v-if="mayAskToNotify" type="button" class="btn quiet lead" :disabled="asking.busy()" @click="asking.run()">Allow…</button>
      </span>
    </div>
    <SlackRow />
    <div v-if="env.data.value?.shows_notices" class="row">
      <AppIcon class="notice-icon" name="computer" :size="18" />
      <span class="row-main"><span class="row-title">Computer</span></span>
      <span class="row-end"><span class="state state-ok">On</span></span>
    </div>
  </SettingsCard>
  <LoadState :of="env" failed="The settings could not be loaded.">
    <template #default="{ value }">
      <SettingsCard title="Notify">
        <div v-for="need in NEEDS" :key="need.id" class="row">
          <span class="row-main"><span class="row-title" :title="need.name">{{ need.label }}</span></span>
          <AppSwitch class="row-end" :on="value[need.id]" :label="need.name" hide-label :busy="saving.busy(need.id)" @change="saving.run({ [need.id]: $event }, $event)" />
        </div>
        <DayNotice :day="value.notify_day" :busy="saving.busy('notify_day')" @change="saving.run({ notify_day: $event }, !!$event.at)" />
      </SettingsCard>
    </template>
  </LoadState>
</template>

<style scoped>
.notice-icon {
  flex: none;
  color: var(--ink-3);
}
</style>
