<script setup lang="ts">
// The name of what is written on a sheet: a field of one line in the shape of the others, with
// room for what adds at its left and what sends at its right.
defineProps<{ label: string }>();
const title = defineModel<string>({ required: true });
</script>

<template>
  <div class="prompt-box title-field">
    <slot name="adds" />
    <input v-model="title" type="text" :aria-label="label" :placeholder="label" autocomplete="off">
    <slot />
  </div>
</template>

<style scoped>
.title-field {
  --in: 32px;
  --h-button: var(--in);
  flex-direction: row;
  align-items: center;
  gap: 6px;
  padding: 5px;
  border-radius: var(--r-float);
}
.title-field > input {
  flex: 1;
  min-width: 0;
  min-height: var(--in);
  padding: 0;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  text-overflow: ellipsis;
  outline: none;
}
.title-field > input:first-child {
  padding-left: 8px;
}
.title-field > input::placeholder {
  color: var(--ink-3);
}
.title-field > :deep(.icon-btn) {
  width: var(--in);
  height: var(--in);
  margin-block: 0;
}
.title-field > :deep(.btn) {
  border-radius: calc(var(--r-float) - 5px);
}
@media (max-width: 860px) {
  .title-field {
    --in: 36px;
    padding: 3px;
  }
  /* A finger has the whole height of the field. */
  .title-field > input {
    min-height: 42px;
    margin-block: -3px;
  }
  .title-field > :deep(.icon-btn) {
    position: relative;
  }
  .title-field > :deep(.icon-btn)::after {
    content: "";
    position: absolute;
    inset: -4px -2px;
  }
}
@media (max-width: 720px) {
  .title-field > input {
    font-size: 16px; /* a phone enlarges the page for smaller type */
  }
}
</style>
