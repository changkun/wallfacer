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
/* The button of a model is wider than its logo, which stands below the mark of what can be added. */
.under-field > :deep(.model-field:first-child) {
  margin-left: -7px;
}
/* What opens is as wide as its words, and as high as the line. */
.under-field > :deep(.select-button) {
  width: auto;
  max-width: 100%;
  min-height: var(--h-control-sm);
}
@media (max-width: 860px) {
  .under-field > :deep(.model-field:first-child) {
    margin-left: -13px;
  }
  .under-field > :deep(.select-button) {
    min-height: 40px;
    margin-left: -6px;
  }
}
</style>
