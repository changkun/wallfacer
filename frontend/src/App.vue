<script setup lang="ts">
import { RouterView } from 'vue-router';
import AppLayout from './shell/AppLayout.vue';
import FirstRunPage from './shell/FirstRunPage.vue';
import { useWorkspaceGate } from './shell/useWorkspaceGate';

const workspaceMissing = useWorkspaceGate();
</script>

<template>
  <AppLayout>
    <FirstRunPage v-if="workspaceMissing" />
    <RouterView v-else />
  </AppLayout>
</template>
