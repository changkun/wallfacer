<script setup lang="ts">
// Said in place of the numbers when there are none. A shorter period leads on
// to all time, where there may be some.
import { useRoute } from 'vue-router';

defineProps<{ all: boolean; none: string; never: string }>();
const route = useRoute();
</script>

<template>
  <div class="card compact nothing">
    <span>{{ all ? never : none }}</span>
    <RouterLink v-if="!all" class="btn ghost sm" replace :to="{ query: { ...route.query, days: '0' } }">Show all time</RouterLink>
  </div>
</template>

<style scoped>
.nothing {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 14px;
  color: var(--ink-3);
}
</style>
