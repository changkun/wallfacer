<script setup lang="ts">
// The line under a field: what the text goes with, in words without a frame. It begins below the
// mark of what can be added, and a press on it leaves the cursor in the text.
</script>

<template>
  <div class="under-field" @mousedown.prevent><slot /></div>
</template>

<style scoped>
.under-field {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 14px;
  min-width: 0;
  min-height: var(--h-control-sm);
  padding: 0 15px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.under-field:empty {
  display: none;
}
</style>
