<script setup lang="ts">
// The name of what is written in a window, above its text and without a frame. While it is
// empty it shows what takes its place.
defineProps<{ label: string; placeholder?: string }>();
const title = defineModel<string>({ required: true });
</script>

<template>
  <input v-model="title" type="text" class="title-field" :aria-label="label" :placeholder="placeholder || label" autocomplete="off">
</template>

<style scoped>
.title-field {
  box-sizing: border-box;
  width: 100%;
  min-height: var(--h-control);
  padding: 0;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-lg);
  font-weight: var(--fw-medium);
  text-overflow: ellipsis;
  outline: none;
}
.title-field::placeholder {
  color: var(--ink-4);
}
@media (max-width: 720px) {
  .title-field {
    font-size: 16px; /* a phone enlarges the page for smaller type */
  }
}
</style>
