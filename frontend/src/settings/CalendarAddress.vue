<script setup lang="ts">
// Connects the calendar at an address, which every calendar service can give out.
import { ref } from 'vue';
import { call } from '../stores/call';
import { useAction } from '../ui/action';

const props = defineProps<{ reload: () => Promise<void> }>();

const address = ref('');
const connecting = useAction(async () => {
  await call('POST /api/calendars/addresses', { body: { address: address.value.trim(), name: '' } });
  address.value = '';
  await props.reload();
}, { failed: 'The calendar was not connected.', inline: true });
</script>

<template>
  <form class="row row-stacks" aria-label="Calendar URL" @submit.prevent="connecting.run()">
    <span class="row-main">
      <span class="row-title">Calendar URL</span>
      <span v-if="connecting.error.value" class="row-help calendar-address__wrong" role="alert">{{ connecting.error.value }}</span>
      <span class="row-help">
        The iCal address from the settings of your calendar. In Google Calendar: “Secret address in iCal format”.
      </span>
    </span>
    <input v-model="address" class="row-end field" type="text" inputmode="url" aria-label="URL" placeholder="https://…/basic.ics" autocomplete="off" spellcheck="false">
    <button type="submit" class="btn sm" aria-label="Connect calendar URL" :disabled="connecting.busy() || !address.trim()">{{ connecting.busy() ? 'Connecting…' : 'Connect' }}</button>
  </form>
</template>

<style scoped>
.calendar-address__wrong {
  color: var(--err-ink);
}
</style>
