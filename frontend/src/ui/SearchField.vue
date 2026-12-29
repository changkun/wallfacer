<script setup lang="ts">
// The field that finds something in a list or on a page. It reads like the words around it, and has
// a ground while somebody searches. Escape and the cross empty it.
import { ref } from 'vue';
import AppIcon from './AppIcon.vue';
import type { IconName } from './icons';

withDefaults(defineProps<{
  /** What it finds, as in "Find a spec". */
  label: string;
  /** What stands in it while it is empty, where that is shorter. */
  placeholder?: string;
  hint?: string;
  icon?: IconName;
}>(), { icon: 'search' });
const text = defineModel<string>({ required: true });
defineEmits<{ enter: [] }>();

const input = ref<HTMLInputElement | null>(null);
function clear() {
  text.value = '';
  input.value?.focus();
}
</script>

<template>
  <div class="search-field" :class="{ 'search-field--on': text }">
    <AppIcon :name="icon" :size="16" />
    <span class="search-field__in" :data-rest="placeholder ?? label"><input
      ref="input" v-model="text" type="text" size="1" :aria-label="label" :placeholder="placeholder ?? label" :title="hint" autocomplete="off" spellcheck="false"
      @keydown.escape.prevent="text = ''" @keydown.enter.prevent="$emit('enter')"
    ></span>
    <button v-if="text" type="button" class="reach" title="Clear search" aria-label="Clear search" @click="clear"><AppIcon name="close" :size="12" /></button>
  </div>
</template>

<style scoped>
.search-field {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 8px;
  box-sizing: border-box;
  min-width: 0;
  height: max(var(--h-control), var(--touch));
  padding: 0 8px;
  border-radius: var(--r-sm);
  color: var(--ink-3);
  transition: background var(--dur-hover);
}
.search-field:hover {
  background: var(--bg-hover);
}
.search-field:focus-within,
.search-field--on {
  background: var(--bg-active);
}
/* As wide as the words it rests with, where nothing makes it wider. */
.search-field__in {
  flex: 1;
  display: grid;
  align-items: center;
  align-self: stretch;
  min-width: 0;
  overflow: hidden;
}
.search-field__in::after {
  content: attr(data-rest);
  grid-area: 1 / 1;
  visibility: hidden;
  font-size: var(--fs-base);
  white-space: pre;
}
.search-field input {
  grid-area: 1 / 1;
  box-sizing: border-box;
  width: 100%;
  min-width: 0;
  height: 100%;
  padding: 0;
  border: none;
  outline: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
}
.search-field input::placeholder {
  color: var(--ink-3);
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
