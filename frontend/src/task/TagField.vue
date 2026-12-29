<script setup lang="ts">
// The tags of a task. A comma or Enter ends a tag, Backspace in the empty field
// takes the last one away.
import { ref } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { isComposing } from '../ui/composing';

const props = defineProps<{ modelValue: string[] }>();
const emit = defineEmits<{ 'update:modelValue': [string[]] }>();

const text = ref('');

function take(all: string) {
  const next = [...props.modelValue];
  for (const tag of all.split(',').map((t) => t.trim())) if (tag && !next.includes(tag)) next.push(tag);
  if (next.length !== props.modelValue.length) emit('update:modelValue', next);
}
function onInput() {
  const end = text.value.lastIndexOf(',');
  if (end < 0) return;
  take(text.value.slice(0, end));
  text.value = text.value.slice(end + 1).trimStart();
}
function finish() {
  take(text.value);
  text.value = '';
}
function onKeydown(e: KeyboardEvent) {
  if (isComposing(e)) return;
  if (e.key === 'Enter' && !e.metaKey && !e.ctrlKey && text.value.trim()) {
    e.preventDefault();
    finish();
  } else if (e.key === 'Backspace' && !text.value && props.modelValue.length) {
    e.preventDefault();
    emit('update:modelValue', props.modelValue.slice(0, -1));
  }
}
</script>

<template>
  <div class="field chips-field">
    <span v-for="tag in modelValue" :key="tag" class="chip">
      <span class="chip__text">{{ tag }}</span>
      <button type="button" class="reach chip__remove" :aria-label="`Remove the tag ${tag}`" @click="emit('update:modelValue', modelValue.filter((t) => t !== tag))"><AppIcon name="close" :size="11" /></button>
    </span>
    <!-- A tag still being typed when the form is sent counts. -->
    <input
      v-model="text" type="text" class="chips-field__input" aria-label="Add a tag" :placeholder="modelValue.length ? '' : 'ui, docs, …'"
      autocomplete="off" @input="onInput" @keydown="onKeydown" @blur="finish"
    >
  </div>
</template>

<style scoped src="./chips.css"></style>
