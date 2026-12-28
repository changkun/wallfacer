<script setup lang="ts">
// Under which address a device finds this computer, and the code that lets it in.
import { computed, ref, watch } from 'vue';
import { api } from '../api/client';
import type { DeviceBy, DeviceCode, DeviceWay, OtherDevices } from '../api/types';
import { shortAddress, time } from '../lib/format';
import { CONNECT } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import CodeToEnter from '../ui/CodeToEnter.vue';
import QrCode from '../ui/QrCode.vue';
import SettingsCard from '../ui/SettingsCard.vue';

const props = defineProps<{ found: OtherDevices }>();
const emit = defineEmits<{ chosen: [OtherDevices] }>();

const WHERE: Record<DeviceBy, string> = {
  name: 'In the same network, by name', network: 'In the same network', tailscale: 'Anywhere, over Tailscale', own: 'Your own address',
};
const way = computed<DeviceWay | undefined>(() => props.found.ways[0]);
const entering = ref(false);
const own = ref('');
const shown = computed<DeviceBy>(() => (entering.value || !way.value ? 'own' : way.value.by));
const ways = computed(() => [
  ...props.found.ways.map((w) => ({ value: w.by, label: WHERE[w.by], hint: shortAddress(w.address) })),
  ...(props.found.ways.some((w) => w.by === 'own') ? [] : [{ value: 'own' as DeviceBy, label: `${WHERE.own}…`, hint: 'Of a tunnel or a proxy that you have set up' }]),
]);

const choosing = useAction(async (by: DeviceBy) => {
  emit('chosen', await api<OtherDevices>('PUT', '/api/devices/way', { by, address: by === 'own' ? own.value.trim() : '' }));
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
const offering = useAction(async () => { code.value = await api<DeviceCode>('POST', '/api/devices/code'); }, { failed: 'There is no code.' });
// A code is good for one device, so it is gone once there is another one.
watch(() => props.found.devices[0]?.id, () => { code.value = null; });
const typed = computed(() => (code.value ? `${code.value.code.slice(0, 4)}-${code.value.code.slice(4)}` : ''));
</script>

<template>
  <SettingsCard title="Connect a phone or another computer">
    <div class="row row-stacks">
      <span class="row-main">
        <span class="row-title">Where you use it</span>
        <span v-if="!found.ways.length" class="row-help">Wallfacer listens only on this computer. Start it with <code>-addr :8080</code>, or enter the address of a tunnel.</span>
        <span v-else-if="way && !entering && !way.encrypted" class="row-help">{{ shortAddress(way.address) }}. Not encrypted: others in this network could read along.</span>
        <span v-else-if="way && !entering" class="row-help">{{ shortAddress(way.address) }}</span>
        <span v-else class="row-help">It has to lead to this computer. An address with https is encrypted.</span>
      </span>
      <AppSelect v-if="found.ways.length" class="row-end" :model-value="shown" :options="ways" aria-label="Where you use it" :disabled="choosing.busy()" @update:model-value="choose" />
    </div>
    <form v-if="shown === 'own' && (entering || !way)" class="row row-stacks" aria-label="Your own address" @submit.prevent="choosing.run('own')">
      <span class="row-main">
        <span class="row-title">Your own address</span>
        <span v-if="choosing.error.value" class="row-help connect-device__wrong" role="alert">{{ choosing.error.value }}</span>
      </span>
      <input v-model="own" class="row-end field" type="text" inputmode="url" aria-label="Your own address" placeholder="https://board.example.com" autocomplete="off" spellcheck="false">
      <button type="submit" class="btn sm" :disabled="choosing.busy() || !own.trim()">Save</button>
    </form>
    <template v-if="way && !entering">
      <div v-if="code && !ended" class="row connect-device__code">
        <QrCode :text="`${way.address}${CONNECT}#${code.code}`" label="Code for the camera of the phone" />
        <span class="row-main">
          <span class="row-title">Point the camera of the phone at it</span>
          <span class="row-help">Or open {{ shortAddress(way.address) }} there and enter</span>
          <CodeToEnter :code="typed" />
          <span class="row-help" role="status">Good for one device, until {{ time(code.until) }}. It can do all that you can do here.</span>
        </span>
      </div>
      <div v-else class="row">
        <span class="row-main">
          <span class="row-title">{{ ended ? 'The code has ended' : 'Code' }}</span>
          <span class="row-help">Good for one device and ten minutes</span>
        </span>
        <span class="row-end"><button type="button" class="btn sm" :disabled="offering.busy()" @click="offering.run()">{{ ended ? 'Show a new code' : 'Show a code' }}</button></span>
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
