<script setup lang="ts">
// The name of what is written on a sheet, above its text.
defineProps<{ label: string }>();
const title = defineModel<string>({ required: true });
</script>

<template>
  <input v-model="title" type="text" class="title-field sheet-box" :aria-label="label" :placeholder="label" autocomplete="off">
</template>

<style scoped>
.title-field {
  width: 100%;
  min-height: calc(var(--h-control) + 8px);
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  text-overflow: ellipsis;
  outline: none;
}
.title-field::placeholder {
  color: var(--ink-3);
}
@media (max-width: 720px) {
  .title-field {
    font-size: 16px; /* a phone enlarges the page for smaller type */
  }
}
</style>
