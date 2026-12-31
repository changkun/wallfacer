<script setup lang="ts">
// A short code that the person types in somewhere else: large, and with room
// between the characters, so that none is misread.
defineProps<{ code: string }>();
</script>

<template><span class="code-to-enter">{{ code }}</span></template>

<style scoped>
.code-to-enter {
  font: var(--fw-strong) var(--fs-2xl) / 1 var(--font-sans);
  font-variant-numeric: tabular-nums slashed-zero;
  letter-spacing: 0.08em;
  /* One press selects the whole code. */
  user-select: all;
}
</style>
