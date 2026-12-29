<script setup lang="ts">
// The field above a list that finds something in it. Escape and the cross empty it.
import AppIcon from './AppIcon.vue';

defineProps<{ /** What it finds, as in "Find a spec". */ label: string }>();
const text = defineModel<string>({ required: true });
defineEmits<{ enter: [] }>();
</script>

<template>
  <div class="search-field">
    <AppIcon name="search" :size="13" />
    <input v-model="text" type="text" :aria-label="label" :placeholder="label" autocomplete="off" spellcheck="false" @keydown.escape.prevent="text = ''" @keydown.enter.prevent="$emit('enter')">
    <button v-if="text" type="button" class="reach" title="Clear search" aria-label="Clear search" @click="text = ''"><AppIcon name="close" :size="12" /></button>
  </div>
</template>

<style scoped>
.search-field {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 6px;
  box-sizing: border-box;
  min-width: 0;
  height: max(var(--h-control), calc(var(--touch) + 2px));
  padding: 0 8px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-sm);
  background: var(--bg-card);
  color: var(--ink-3);
}
.search-field:focus-within {
  border-color: var(--ink-4);
}
.search-field input {
  flex: 1;
  min-width: 0;
  align-self: stretch;
  padding: 0;
  border: none;
  outline: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
}
.search-field button {
  display: inline-flex;
  padding: 2px;
  border: none;
  background: none;
  color: var(--ink-3);
  cursor: pointer;
}
</style>
