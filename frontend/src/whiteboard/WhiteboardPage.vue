<script setup lang="ts">
// Each workspace has its own drawing, and so its own canvas.
import { useConfigStore } from '../stores/config';
import WhiteboardCanvas from './WhiteboardCanvas.vue';

const config = useConfigStore();
</script>

<template>
  <WhiteboardCanvas v-if="config.workspaceId" :key="config.workspaceId" :workspace="config.workspaceId" />
</template>
