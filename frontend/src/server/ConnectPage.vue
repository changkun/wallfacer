<script setup lang="ts">
// Confirms the code that a computer shows. The computer then acts for this
// person, so the page says when not to go on.
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { WaitingComputer } from '../api/types';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import { useAction } from '../ui/action';
import { useResource } from '../ui/resource';
import NarrowPage from './NarrowPage.vue';
import { useProfileStore } from './profile';

const profile = useProfileStore();
const route = useRoute();
const router = useRouter();

// Written as the computer shows it, so that the two can be compared.
const code = computed(() => (route.query.code?.toString() ?? '').toUpperCase());
const typed = ref('');
const address = computed(() => `/api/connect/${encodeURIComponent(code.value)}`);
const computer = useResource(
  async (signal) => (code.value ? profile.ask<WaitingComputer>('GET', address.value, undefined, signal) : null),
  { forgetOn: [code] },
);

const organizations = computed(() => (profile.me?.organizations ?? []).map((o) => ({ value: o.slug, label: o.name })));
const organization = ref(profile.me?.open ?? '');
const connected = ref(false);
const connecting = useAction(async () => {
  await profile.ask('POST', address.value, { organization: organization.value });
  connected.value = true;
}, { failed: 'The computer was not connected.' });

function look() {
  if (typed.value.trim()) void router.replace({ query: { code: typed.value.trim() } });
}
</script>

<template>
  <NarrowPage v-if="connected" :title="`${computer.data.value?.name} is connected`">
    <p>You can close this page and go on there.</p>
  </NarrowPage>
  <NarrowPage v-else-if="!code" title="Connect a computer">
    <form class="connect-form" @submit.prevent="look">
      <label class="connect-form">
        <span>Code that the computer shows</span>
        <input v-model="typed" class="field" autocomplete="off" autocapitalize="characters" spellcheck="false" placeholder="BCDF-GHJK">
      </label>
      <button type="submit" class="btn lg" :disabled="!typed.trim()">Next</button>
    </form>
  </NarrowPage>
  <NarrowPage v-else title="Connect a computer">
    <LoadState v-slot="{ value }" :of="computer" :lines="2" failed="The computer was not found.">
      <template v-if="value">
        <dl class="connect-facts">
          <dt>Computer</dt><dd>{{ value.name }}</dd>
          <dt>Code</dt><dd><samp class="connect-code">{{ code }}</samp></dd>
          <dt>Organization</dt>
          <dd>
            <AppSelect v-if="organizations.length > 1" v-model="organization" :options="organizations" aria-label="Organization" block />
            <template v-else>{{ organizations[0]?.label }}</template>
          </dd>
        </dl>
        <p>Connect it only if you started this yourself and it shows the same code. It can then do in Wallfacer what you can do.</p>
        <button type="button" class="btn lg" :disabled="connecting.busy() || !organization" @click="connecting.run()">Connect</button>
      </template>
    </LoadState>
  </NarrowPage>
</template>

<style scoped>
.connect-form {
  display: grid;
  gap: 8px;
}
form.connect-form {
  gap: 14px;
}
.connect-facts {
  display: grid;
  grid-template-columns: auto 1fr;
  align-items: center;
  gap: 8px 16px;
  margin: 0;
}
dt {
  color: var(--ink-3);
}
dd {
  min-width: 0;
  margin: 0;
  overflow-wrap: anywhere;
}
.connect-code {
  font-size: var(--fs-lg);
}
</style>
