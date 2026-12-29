<script setup lang="ts">
// A list that is written with one entry in each line, such as paths. It is a row of a card.
import { computed } from 'vue';

defineProps<{ label: string; help?: string; placeholder?: string }>();
const entries = defineModel<string[]>({ required: true });
/** Somebody has written something and left the field. */
const emit = defineEmits<{ written: [] }>();

const text = computed({ get: () => entries.value.join('\n'), set: (t) => { entries.value = t.split('\n'); } });
</script>

<template>
  <label class="row lines-field">
    <span class="row-main">
      <span class="row-title">{{ label }}</span>
      <span v-if="help" class="row-help">{{ help }}</span>
    </span>
    <textarea v-model="text" class="field" :aria-label="label" :rows="Math.max(2, entries.length + 1)" :placeholder="placeholder" spellcheck="false" autocapitalize="off" @change="emit('written')" />
  </label>
</template>

<style scoped>
.lines-field {
  flex-wrap: wrap;
  row-gap: 4px;
  padding-bottom: 6px;
}
.lines-field > .field {
  flex: 1 1 100%;
  font-family: var(--font-mono);
  font-size: var(--fs-sm);
  resize: vertical;
}
</style>
