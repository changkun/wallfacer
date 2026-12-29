<script setup lang="ts">
// Under which address a device finds this computer, and the code that lets it in.
import { computed, ref, watch } from 'vue';
import type { DeviceBy, DeviceCode, DeviceWay, OtherDevices } from '../api/types';
import { shortAddress, time } from '../lib/format';
import { CONNECT } from '../lib/links';
import { useNow } from '../lib/useNow';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import CodeToEnter from '../ui/CodeToEnter.vue';
import CommandLine from '../ui/CommandLine.vue';
import QrCode from '../ui/QrCode.vue';
import SettingsCard from '../ui/SettingsCard.vue';

const props = defineProps<{ found: OtherDevices }>();
const emit = defineEmits<{ chosen: [OtherDevices] }>();

const WHERE: Record<DeviceBy, string> = {
  name: 'Local network, by name', network: 'Local network', tailscale: 'Tailscale', own: 'Custom address',
};
const OWN_HINT = 'Your own tunnel or proxy';
const way = computed<DeviceWay | undefined>(() => props.found.ways[0]);
const entering = ref(false);
const own = ref('');
const shown = computed<DeviceBy>(() => (entering.value || !way.value ? 'own' : way.value.by));
const ways = computed(() => [
  ...props.found.ways.map((w) => ({ value: w.by, label: WHERE[w.by], hint: shortAddress(w.address) })),
  ...(props.found.ways.some((w) => w.by === 'own') ? [] : [{ value: 'own' as DeviceBy, label: `${WHERE.own}…`, hint: OWN_HINT }]),
]);
const value = computed(() => (way.value && !entering.value ? `${WHERE[way.value.by]} · ${shortAddress(way.value.address)}` : WHERE.own));

const choosing = useAction(async (by: DeviceBy) => {
  emit('chosen', await call('PUT /api/devices/way', { body: { by, address: by === 'own' ? own.value.trim() : '' } }));
  entering.value = false;
}, { failed: 'The address was not saved.', inline: true });
function choose(by: DeviceBy) {
  choosing.clearError();
  if (by !== 'own') return void choosing.run(by);
  own.value = props.found.ways.find((w) => w.by === 'own')?.address ?? '';
  entering.value = true;
}

const code = ref<DeviceCode | null>(null);
const now = useNow();
const ended = computed(() => !!code.value && now.value >= Date.parse(code.value.until));
const offering = useAction(async () => { code.value = await call('POST /api/devices/code'); }, { failed: 'No code was created.' });
// A code is good for one device, so it is gone once there is another one.
watch(() => props.found.devices[0]?.id, () => { code.value = null; });
const typed = computed(() => (code.value ? `${code.value.code.slice(0, 4)}-${code.value.code.slice(4)}` : ''));
</script>

<template>
  <SettingsCard title="Connect a device">
    <div v-if="!way && found.command" class="row">
      <span class="row-main">
        <span class="row-title">To connect over the network, stop Wallfacer and run</span>
        <CommandLine :command="found.command" />
      </span>
    </div>
    <div v-else class="row row-stacks">
      <span class="row-main">
        <span class="row-title">Connect over</span>
        <span v-if="way && !entering && !way.encrypted" class="row-help">Not encrypted: others on this network can read the traffic.</span>
      </span>
      <span v-if="!way" class="row-end">No network address found</span>
      <AppSelect v-else class="row-end" :model-value="shown" :options="ways" :text="value" aria-label="Connect over" :disabled="choosing.busy()" @update:model-value="choose" />
    </div>
    <form v-if="shown === 'own' && (entering || !way)" class="row row-stacks" aria-label="Custom address" @submit.prevent="choosing.run('own')">
      <span class="row-main">
        <span class="row-title">Custom address</span>
        <span v-if="choosing.error.value" class="row-help connect-device__wrong" role="alert">{{ choosing.error.value }}</span>
        <span v-else-if="!way" class="row-help">{{ OWN_HINT }}</span>
      </span>
      <input v-model="own" class="row-end field" type="text" inputmode="url" aria-label="Custom address" placeholder="https://board.example.com" autocomplete="off" spellcheck="false">
      <button type="submit" class="btn sm" :disabled="choosing.busy() || !own.trim()">Save</button>
    </form>
    <template v-if="way && !entering">
      <div v-if="code && !ended" class="row connect-device__code">
        <QrCode :text="`${way.address}${CONNECT}#${code.code}`" label="QR code" />
        <span class="row-main">
          <span class="row-title">Scan with your phone</span>
          <span class="row-help">Or open {{ shortAddress(way.address) }} on the device and enter</span>
          <CodeToEnter :code="typed" />
          <span class="row-help" role="status">Valid for one device until {{ time(code.until) }}. The device gets full access.</span>
        </span>
      </div>
      <div v-else class="row">
        <span class="row-main"><span class="row-title">{{ ended ? 'The code has expired' : 'Code for one device' }}</span></span>
        <span class="row-end"><button type="button" class="btn sm" :disabled="offering.busy()" @click="offering.run()">{{ ended ? 'Show new code' : 'Show code' }}</button></span>
      </div>
    </template>
  </SettingsCard>
</template>

<style scoped>
.connect-device__wrong {
  color: var(--err-ink);
}
.connect-device__code .row-main {
  gap: 8px;
}
@container (max-width: 480px) {
  .connect-device__code {
    flex-direction: column;
    align-items: flex-start;
  }
}
</style>
