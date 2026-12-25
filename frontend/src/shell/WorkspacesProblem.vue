<script setup lang="ts">
// Says that the list of workspaces could not be loaded.
import { useWorkspacesStore } from '../stores/workspaces';

const workspaces = useWorkspacesStore();
</script>

<template>
  <p v-if="workspaces.error" class="workspaces-problem" role="alert">
    The workspaces could not be loaded. {{ workspaces.error }}
    <button type="button" class="btn sm ghost" :disabled="workspaces.loading" @click="workspaces.list()">Try again</button>
  </p>
</template>

<style scoped>
.workspaces-problem {
  margin: 0;
  color: var(--err-ink);
}
</style>
