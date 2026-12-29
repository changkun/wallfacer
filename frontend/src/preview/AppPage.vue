<script setup lang="ts">
// The page of an app that runs from a working copy, inside the console. It comes from
// another port, so its scripts reach nothing of the console. It may do what a page does,
// but not take the place of the console.
import AppIcon from '../ui/AppIcon.vue';

defineProps<{ address: string; /** Whether the page allows to be shown inside another one. */ framed: boolean; phone: boolean }>();

/** The app runs where wallfacer does, and its address leads to the computer of the browser. */
const here = /^(localhost|127\.\d+\.\d+\.\d+|\[::1\])$/.test(window.location.hostname);
</script>

<template>
  <iframe
    v-if="here && framed" class="app-page" :class="{ 'app-page--phone': phone }" :src="address" title="The app"
    sandbox="allow-scripts allow-same-origin allow-forms allow-modals allow-popups allow-popups-to-escape-sandbox allow-downloads" referrerpolicy="no-referrer"
  />
  <p v-else-if="here" class="app-page__instead">This page cannot be shown here. <a class="link" :href="address" target="_blank" rel="noopener">Open <AppIcon name="external" :size="12" /></a></p>
  <p v-else class="app-page__instead">The app runs at {{ address }} on the computer with Wallfacer. Open Wallfacer there to see it.</p>
</template>

<style scoped>
.app-page {
  flex: 1 0 460px;
  align-self: center;
  width: 100%;
  min-height: 460px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  /* An app without a colour of its own expects the white of a browser. */
  background: Canvas;
  color-scheme: light;
}
.app-page--phone {
  width: min(390px, 100%);
  flex-basis: 720px;
}
.app-page__instead {
  margin: 0;
  color: var(--ink-2);
  font-size: var(--fs-base);
}
</style>
