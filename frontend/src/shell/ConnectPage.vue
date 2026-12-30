<script setup lang="ts">
// Lets another device in, such as a phone, with the code that the settings on the computer
// show. The camera opens it with the code behind the "#", which no server gets to see.
import { ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { CONNECT } from '../lib/links';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import BrandMark from '../ui/BrandMark.vue';
import { t } from '../i18n';

const route = useRoute();
const router = useRouter();
const code = ref(route.path === CONNECT ? route.hash.slice(1) : '');

const connecting = useAction(async () => {
  await call('POST /api/devices/connect', { body: { code: code.value } });
  // Everything is loaded anew, now with the key.
  window.location.replace(route.path === CONNECT ? '/' : route.fullPath);
}, { failed: t('This device is not connected.'), inline: true });

if (code.value) {
  void router.replace(CONNECT); // it is good once, and nothing to come back to
  void connecting.run();
}
</script>

<template>
  <main class="connect-page">
    <BrandMark :size="44" />
    <h1>Connect device</h1>
    <p id="connect-how">On your computer, open Settings › Devices and press Show code.</p>
    <form class="connect-page__form" @submit.prevent="connecting.run()">
      <input
        v-model="code" class="field connect-page__code" type="text" :aria-label="t('Code', { as: 'to enter' })" aria-describedby="connect-how" placeholder="ABCD-EFGH"
        autocapitalize="characters" autocomplete="one-time-code" spellcheck="false" enterkeyhint="go"
      >
      <button type="submit" class="btn lg" :disabled="connecting.busy() || !code.trim()">{{ connecting.busy() ? t('Connecting…') : t('Connect') }}</button>
    </form>
    <p class="connect-page__wrong"><span v-if="connecting.error.value" role="alert">{{ connecting.error.value }}</span></p>
  </main>
</template>

<style scoped>
.connect-page {
  display: grid;
  justify-items: center;
  align-content: center;
  gap: 12px;
  min-height: 100dvh;
  padding: 24px;
  color: var(--ink-2);
  text-align: center;
}
h1 {
  margin: 6px 0 0;
  font-size: var(--fs-xl);
  font-weight: var(--fw-strong);
  color: var(--ink);
}
p {
  max-width: 340px;
  margin: 0;
  line-height: 1.45;
  word-break: keep-all; /* Chinese goes on in the next line after a comma */
}
.connect-page__form {
  display: grid;
  gap: 10px;
  width: min(280px, 100%);
  margin-top: 8px;
}
/* 16px or more keeps a phone from zooming in on the field. */
.connect-page__code {
  width: 100%;
  height: 44px;
  font-size: 20px;
  text-align: center;
  text-transform: uppercase;
}
/* What went wrong has its room before. */
.connect-page__wrong {
  min-height: 3em;
  color: var(--err-ink);
  font-size: var(--fs-sm);
}
</style>
