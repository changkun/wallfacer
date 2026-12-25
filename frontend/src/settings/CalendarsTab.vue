<script setup lang="ts">
// The calendars that the person has connected, and the ways to connect more.
import { api } from '../api/client';
import type { CalendarSettings } from '../api/types';
import { useAction } from '../ui/action';
import { keepFresh } from '../ui/keepFresh';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from '../ui/SettingsCard.vue';
import CalendarAccount from './CalendarAccount.vue';
import CalendarAddress from './CalendarAddress.vue';
import CalendarGoogleApp from './CalendarGoogleApp.vue';
import CalendarPermission from './CalendarPermission.vue';

// Only the server learns what the person answers to macOS or Google.
const goesOn = (now?: CalendarSettings) => !!now && (now.accounts.some((a) => a.reading) || !!now.connecting && !now.connecting.problem);
const settings = keepFresh(useResource((signal) => api<CalendarSettings>('GET', '/api/calendars', undefined, signal)), goesOn);

const reading = useAction(async () => {
  await api('POST', '/api/calendars/reload');
  await settings.reload();
}, { failed: 'The calendars were not read.' });

const connecting = (now: CalendarSettings, kind: 'mac' | 'google') => (now.connecting?.kind === kind ? now.connecting : undefined);
/** One Mac is connected once, and again only when something is wrong with it. */
const offersMac = (now: CalendarSettings) => now.mac && !now.accounts.some((a) => a.kind === 'mac' && !a.problem);
</script>

<template>
  <LoadState :of="settings" failed="The calendars could not be loaded.">
    <template #default="{ value: now }">
      <SettingsCard v-if="now.accounts.length" title="Your calendars">
        <template #state>
          <button type="button" class="btn quiet" :disabled="reading.busy()" @click="reading.run()">{{ reading.busy() ? 'Reading…' : 'Read now' }}</button>
        </template>
        <CalendarAccount v-for="account in now.accounts" :key="account.id" :account="account" :reload="settings.reload" />
      </SettingsCard>

      <SettingsCard title="Connect a calendar">
        <CalendarPermission v-if="offersMac(now)" kind="mac" title="Calendar of this Mac" available :connecting="connecting(now, 'mac')" :reload="settings.reload">
          Everything in Apple’s Calendar, also from iCloud, Google and Exchange. Wallfacer only reads. macOS asks for full access, as it has no smaller
          permission for reading, and names the program in which Wallfacer was started.
        </CalendarPermission>
        <CalendarAddress :reload="settings.reload" />
        <CalendarPermission kind="google" title="Google account" :available="!!now.google.client_id" :connecting="connecting(now, 'google')" :reload="settings.reload">
          {{ now.google.client_id ? 'All calendars of an account at once. Wallfacer asks only for the right to read.' : 'All calendars of an account at once. This needs an app of your own at Google; enter its client ID below. For one calendar, its address is less work.' }}
        </CalendarPermission>
      </SettingsCard>

      <CalendarGoogleApp :app="now.google" :reload="settings.reload" />
    </template>
  </LoadState>
</template>
