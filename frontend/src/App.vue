<script setup lang="ts">
// The console, or the page that lets this device in. Nothing of the console is there
// before: it would ask the server for much, and be refused.
import { provide } from 'vue';
import { useRoute } from 'vue-router';
import { shutOut } from './api/client';
import MentionChip from './chat/MentionChip.vue';
import ConnectPage from './shell/ConnectPage.vue';
import ConsoleFrame from './shell/ConsoleFrame.vue';
import { CHIP } from './ui/named';

const route = useRoute();
provide(CHIP, MentionChip);
</script>

<template>
  <ConnectPage v-if="shutOut || route.meta.alone" />
  <ConsoleFrame v-else />
</template>
