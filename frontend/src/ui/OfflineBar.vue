<script setup lang="ts">
// Says over a page that the server is away. Without it, what is on the page would pass
// for what goes on now.
import { useConnection } from '../lib/connection';
import AppIcon from './AppIcon.vue';

const connection = useConnection();
</script>

<template>
  <p v-if="connection.offline" class="offline frost" role="status">
    <AppIcon name="warning" /> No connection to Wallfacer. What you see may be out of date. Trying again…
  </p>
</template>

<style scoped>
.offline {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  padding: 6px 16px 6px 20px;
  --frost-on: color-mix(in srgb, var(--warn) 16%, var(--bg));
  border-bottom: 1px solid var(--rule);
}
</style>
