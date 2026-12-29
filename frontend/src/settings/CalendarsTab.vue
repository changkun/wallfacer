<script setup lang="ts">
// The calendars that the person has connected, and the ways to connect more.
import type { CalendarSettings } from '../api/types';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import { keepFresh } from '../ui/keepFresh';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from '../ui/SettingsCard.vue';
import CalendarAccount from './CalendarAccount.vue';
import CalendarAddress from './CalendarAddress.vue';
import CalendarGoogleApp from './CalendarGoogleApp.vue';
import CalendarPermission from './CalendarPermission.vue';

const CONNECT = { button: 'Connect', failed: 'The calendar was not connected.' };

// Only the server learns what the person answers to macOS or Google.
const goesOn = (now?: CalendarSettings) => !!now && (now.accounts.some((a) => a.reading) || !!now.connecting && !now.connecting.problem);
const settings = keepFresh(useResource((signal) => call('GET /api/calendars', { signal })), goesOn);

const reading = useAction(async () => {
  await call('POST /api/calendars/reload');
  await settings.reload();
}, { failed: 'The calendars were not synced.' });

/** What the person is asked for: a new account of a kind, or more in one that is there. */
const connecting = (now: CalendarSettings, kind: 'mac' | 'google') => (now.connecting?.kind === kind && !now.connecting.account ? now.connecting : undefined);
const asked = (now: CalendarSettings, account: string) => (now.connecting?.account === account ? now.connecting : undefined);
/** One Mac is connected once, and again only when something is wrong with it. */
const offersMac = (now: CalendarSettings) => now.mac && !now.accounts.some((a) => a.kind === 'mac' && !a.problem);
</script>

<template>
  <LoadState :of="settings" failed="The calendars could not be loaded.">
    <template #default="{ value: now }">
      <SettingsCard v-if="now.accounts.length" title="Your calendars">
        <template #state>
          <button type="button" class="btn quiet" :disabled="reading.busy()" @click="reading.run()">{{ reading.busy() ? 'Syncing…' : 'Sync now' }}</button>
        </template>
        <CalendarAccount v-for="account in now.accounts" :key="account.id" :account="account" :connecting="asked(now, account.id)" :reload="settings.reload" />
      </SettingsCard>

      <SettingsCard title="Add calendar">
        <CalendarPermission
          v-if="offersMac(now)" kind="mac" title="Apple Calendar" available label="Connect Apple Calendar" :ask="() => call('POST /api/calendars/mac')" v-bind="CONNECT"
          :connecting="connecting(now, 'mac')" :reload="settings.reload"
        >
          Includes your iCloud, Google and Exchange calendars. macOS asks for full access.
        </CalendarPermission>
        <CalendarAddress :reload="settings.reload" />
        <CalendarPermission
          kind="google" title="Google account" :available="!!now.google.client_id" label="Connect Google account" :ask="() => call('POST /api/calendars/google')" v-bind="CONNECT"
          :connecting="connecting(now, 'google')" :reload="settings.reload"
        >
          {{ now.google.client_id ? 'All calendars of the account, read-only at first' : 'Set up a Google app below first' }}
        </CalendarPermission>
      </SettingsCard>

      <CalendarGoogleApp :app="now.google" :reload="settings.reload" />
    </template>
  </LoadState>
</template>
