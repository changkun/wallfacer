<script setup lang="ts">
// Says that the list of workspaces could not be loaded. While the server is
// away the bar over the page says it, and the list is loaded when it is back.
import { useConnection } from '../lib/connection';
import { useWorkspacesStore } from '../stores/workspaces';

const workspaces = useWorkspacesStore();
const connection = useConnection();
</script>

<template>
  <p v-if="workspaces.error && !connection.offline" class="workspaces-problem" role="alert">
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
