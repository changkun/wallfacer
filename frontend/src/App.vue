<script setup lang="ts">
// The console, or the page that lets this device in. Nothing of the console is there
// before: it would ask the server for much, and be refused.
import { useRoute } from 'vue-router';
import { shutOut } from './api/client';
import ConnectPage from './shell/ConnectPage.vue';
import ConsoleFrame from './shell/ConsoleFrame.vue';
import { usePrefsStore } from './stores/prefs';

const route = useRoute();
usePrefsStore(); // puts the theme on the page, which has no sidebar on a phone
</script>

<template>
  <ConnectPage v-if="shutOut || route.meta.alone" />
  <ConsoleFrame v-else />
</template>
