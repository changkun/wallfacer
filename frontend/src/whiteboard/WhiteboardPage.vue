<script setup lang="ts">
// Each workspace has its own drawing, and so its own canvas.
import WhiteboardCanvas from './WhiteboardCanvas.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

const workspace = useOpenWorkspaceStore();
</script>

<template>
  <WhiteboardCanvas v-if="workspace.id" :key="workspace.id" :workspace="workspace.id" />
</template>
