<script setup lang="ts">
// The only drawing of something that is loading: lines where the content will be. They
// appear after a moment, since most answers are here before.
withDefaults(defineProps<{ lines?: number }>(), { lines: 4 });
</script>

<template>
  <div class="loading-lines" role="status" aria-label="Loading"><i v-for="n in lines" :key="n" /></div>
</template>

<style scoped>
.loading-lines {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 14px 0;
  animation: fade 200ms 250ms backwards;
}
.loading-lines > i {
  height: 12px;
  border-radius: var(--r-xs);
  background: var(--bg-hover);
  animation: breathe 1.5s ease-in-out infinite;
}
.loading-lines > i:nth-child(3n) {
  width: 72%;
}
.loading-lines > i:nth-child(3n + 2) {
  width: 88%;
}
</style>
