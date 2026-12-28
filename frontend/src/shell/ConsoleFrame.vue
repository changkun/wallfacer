<script setup lang="ts">
import { RouterView } from 'vue-router';
import AppLayout from './AppLayout.vue';
import FirstRunPage from './FirstRunPage.vue';
import { useWorkspaceGate } from './useWorkspaceGate';

const workspaceMissing = useWorkspaceGate();
</script>

<template>
  <AppLayout>
    <FirstRunPage v-if="workspaceMissing" />
    <RouterView v-else />
  </AppLayout>
</template>
