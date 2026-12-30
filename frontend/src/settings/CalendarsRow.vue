<script setup lang="ts">
// The calendars that the person has connected, and the ways to connect more.
import { computed } from 'vue';
import type { CalendarSettings } from '../api/types';
import { t, tn } from '../i18n';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import { keepFresh } from '../ui/keepFresh';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import OpenRow from '../ui/OpenRow.vue';
import { useResource } from '../ui/resource';
import CalendarAccount from './CalendarAccount.vue';
import CalendarAddress from './CalendarAddress.vue';
import CalendarGoogleApp from './CalendarGoogleApp.vue';
import { calendarName } from './calendarName';
import CalendarPermission from './CalendarPermission.vue';

const open = defineModel<boolean>('open', { default: false });
const CONNECT = { button: t('Connect'), failed: t('The calendar was not connected.') };

// Only the server learns what the person answers to macOS or Google.
const goesOn = (now?: CalendarSettings) => !!now && (now.accounts.some((a) => a.reading) || !!now.connecting && !now.connecting.problem);
const settings = keepFresh(useResource((signal) => call('GET /api/calendars', { signal })), goesOn);

const reading = useAction(async () => {
  await call('POST /api/calendars/reload');
  await settings.reload();
}, { failed: t('The calendars were not synced.') });

const state = computed(() => {
  const accounts = settings.data.value?.accounts;
  if (!accounts) return settings.error.value ? { look: 'state-warn', label: t('Not loaded') } : undefined;
  if (accounts.some((a) => a.problem)) return { look: 'state-warn', label: t('Not synced') };
  return accounts.length ? { look: 'state-ok', label: t('Connected') } : undefined;
});
const note = computed(() => {
  const accounts = settings.data.value?.accounts ?? [];
  return accounts.length > 1 ? tn(accounts.length, '{0} account', '{0} accounts') : accounts[0] && calendarName(accounts[0]);
});

/** What the person is asked for: a new account of a kind, or one that is there once more. */
const asksFor = (now: CalendarSettings, kind: 'mac' | 'google') => (now.connecting?.kind === kind && !now.connecting.account ? now.connecting : undefined);
/** A computer has one Apple Calendar, so what is asked of it is about the account that is there. */
const isMacThere = (now: CalendarSettings) => now.accounts.some((a) => a.kind === 'mac');
const askedOf = (now: CalendarSettings, { id, kind }: CalendarSettings['accounts'][number]) => (now.connecting?.account === id ? now.connecting : kind === 'mac' ? asksFor(now, 'mac') : undefined);
</script>

<template>
  <OpenRow v-model:open="open" name="Calendars" :note="note">
    <template #icon><AppIcon class="calendars__icon" name="calendar" :size="18" /></template>
    <template #state><span v-if="state" class="state" :class="state.look">{{ state.label }}</span></template>
    <LoadState :of="settings" failed="The calendars could not be loaded." :lines="2">
      <template #default="{ value: now }">
        <CalendarAccount
          v-for="account in now.accounts" :key="account.id" :account="account" :connecting="askedOf(now, account)" :can-ask="account.kind === 'mac' ? now.mac : !!now.google.client_id"
          :syncing="reading.busy()" :reload="settings.reload" @sync="reading.run()"
        />
        <CalendarPermission
          v-if="now.mac && !isMacThere(now)" kind="mac" title="Apple Calendar" label="Connect Apple Calendar" :ask="() => call('POST /api/calendars/mac')" v-bind="CONNECT"
          :connecting="asksFor(now, 'mac')" :reload="settings.reload"
        />
        <CalendarAddress :reload="settings.reload" />
        <CalendarPermission
          v-if="now.google.client_id" kind="google" title="Google" label="Connect Google" :ask="() => call('POST /api/calendars/google')" v-bind="CONNECT"
          :connecting="asksFor(now, 'google')" :reload="settings.reload"
        />
        <CalendarGoogleApp :app="now.google" :reload="settings.reload" />
      </template>
    </LoadState>
  </OpenRow>
</template>

<style scoped>
.calendars__icon {
  flex: none;
  color: var(--ink-3);
}
</style>
