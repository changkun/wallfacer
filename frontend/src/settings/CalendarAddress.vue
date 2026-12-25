<script setup lang="ts">
// Connects the calendar at an address, which every calendar service can give out.
import { ref } from 'vue';
import { api } from '../api/client';
import { useAction } from '../ui/action';

const props = defineProps<{ reload: () => Promise<void> }>();

const address = ref('');
const connecting = useAction(async () => {
  await api('POST', '/api/calendars/addresses', { address: address.value.trim(), name: '' });
  address.value = '';
  await props.reload();
}, { failed: 'The calendar is not connected.', inline: true });
</script>

<template>
  <form class="row row-stacks" aria-label="Address of a calendar" @submit.prevent="connecting.run()">
    <span class="row-main">
      <span class="row-title">Address of a calendar</span>
      <span v-if="connecting.error.value" class="row-help calendar-address__wrong" role="alert">{{ connecting.error.value }}</span>
      <span class="row-help">
        In Google Calendar: Settings, the name of the calendar, Integrate calendar, Secret address in iCal format. iCloud, Outlook and Nextcloud have one too.
        Whoever knows the address can read the calendar, so it is kept with your keys.
      </span>
    </span>
    <input v-model="address" class="row-end field" type="text" inputmode="url" aria-label="Address" placeholder="https://…/basic.ics" autocomplete="off" spellcheck="false">
    <button type="submit" class="btn sm" aria-label="Connect: Address of a calendar" :disabled="connecting.busy() || !address.trim()">{{ connecting.busy() ? 'Reading…' : 'Connect' }}</button>
  </form>
</template>

<style scoped>
.calendar-address__wrong {
  color: var(--err-ink);
}
</style>
