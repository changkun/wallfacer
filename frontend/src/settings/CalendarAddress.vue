<script setup lang="ts">
// Connects the calendar at an address, which every calendar service can give out.
import { ref } from 'vue';
import { t } from '../i18n';
import { call } from '../stores/call';
import { useAction } from '../ui/action';

const props = defineProps<{ reload: () => Promise<void> }>();

const address = ref('');
const connecting = useAction(async () => {
  await call('POST /api/calendars/addresses', { body: { address: address.value.trim(), name: '' } });
  address.value = '';
  await props.reload();
}, { failed: t('The calendar was not connected.'), inline: true });
</script>

<template>
  <form class="row row-stacks" aria-label="iCal URL" @submit.prevent="connecting.run()">
    <span class="row-main">
      <span class="row-title">iCal URL</span>
      <span v-if="connecting.error.value" class="row-help calendar-address__wrong" role="alert">{{ connecting.error.value }}</span>
    </span>
    <input v-model="address" class="row-end field" type="text" inputmode="url" aria-label="iCal URL" placeholder="https://…/basic.ics" autocomplete="off" spellcheck="false">
    <button type="submit" class="btn quiet lead" aria-label="Connect iCal URL" :disabled="connecting.busy() || !address.trim()">{{ connecting.busy() ? t('Connecting…') : t('Connect') }}</button>
  </form>
</template>

<style scoped>
.calendar-address__wrong {
  color: var(--err-ink);
}
</style>
