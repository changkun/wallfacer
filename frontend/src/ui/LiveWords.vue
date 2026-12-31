<script setup lang="ts">
// What goes on at this moment, in one line. A light goes over the words, so that they are seen to
// live while they stay the same.
defineProps<{ text: string }>();
</script>

<template>
  <span class="live-words">{{ text }}</span>
</template>

<style scoped>
/* --words is the color of the text. The light is outside of it at both ends of its way, so it does not jump. */
.live-words {
  display: block;
  min-width: 0;
  overflow: hidden;
  background: linear-gradient(100deg, var(--words, var(--ink-2)) 42%, var(--ink-4) 50%, var(--words, var(--ink-2)) 58%) 100% 0 / 250% 100%;
  background-clip: text;
  color: transparent;
  text-overflow: ellipsis;
  white-space: nowrap;
  animation: shine 2.4s linear infinite;
}
</style>
