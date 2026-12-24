<script setup lang="ts">
import { RouterView } from 'vue-router';
import AppLayout from './shell/AppLayout.vue';
import FirstRunPage from './shell/FirstRunPage.vue';
import { isLocal } from './lib/mode';
import { useWorkspaceGate } from './shell/useWorkspaceGate';

const workspaceMissing = useWorkspaceGate();
</script>

<template>
  <AppLayout v-if="isLocal">
    <FirstRunPage v-if="workspaceMissing" />
    <RouterView v-else />
  </AppLayout>
  <RouterView v-else />
</template>
