<script setup lang="ts">
// The tags of a task. A comma or Enter ends a tag, Backspace in the empty field
// takes the last one away.
import { ref } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { isComposing } from '../ui/composing';
import ValuePanel from '../ui/ValuePanel.vue';

const tags = defineModel<string[]>({ required: true });
const open = defineModel<boolean>('open', { default: false });
defineProps<{ disabled?: boolean; title?: string }>();

const text = ref('');

function take(all: string) {
  const next = [...tags.value];
  for (const tag of all.split(',').map((t) => t.trim())) if (tag && !next.includes(tag)) next.push(tag);
  if (next.length !== tags.value.length) tags.value = next;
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
/** A tag that is still being typed counts, however the panel is closed. */
function show(now: boolean) {
  if (!now) finish();
  open.value = now;
}
function onKeydown(e: KeyboardEvent) {
  if (isComposing(e)) return;
  if (e.key === 'Enter' && !e.metaKey && !e.ctrlKey) {
    e.preventDefault();
    if (text.value.trim()) finish();
    else show(false);
  } else if (e.key === 'Backspace' && !text.value && tags.value.length) {
    e.preventDefault();
    tags.value = tags.value.slice(0, -1);
  }
}
</script>

<template>
  <ValuePanel :open="open" label="Tags" :text="tags.join(t(', '))" :disabled="disabled" :title="title" @update:open="show">
    <div class="tag-field">
      <span v-for="tag in tags" :key="tag" class="chip">
        <span class="chip__text">{{ tag }}</span>
        <button type="button" class="reach chip__remove" :aria-label="t('Remove tag {0}', tag)" @click="tags = tags.filter((other) => other !== tag)"><AppIcon name="close" :size="11" /></button>
      </span>
      <input v-model="text" type="text" class="tag-field__input" aria-label="Add tag" placeholder="Add tag" autocomplete="off" @input="onInput" @keydown="onKeydown">
    </div>
  </ValuePanel>
</template>

<style scoped>
.tag-field {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  box-sizing: border-box;
  width: 240px;
  padding: 8px;
}
.tag-field__input {
  flex: 1;
  min-width: 70px;
  height: 24px;
  padding: 0 4px;
  border: none;
  background: none;
  color: inherit;
  font: inherit;
  outline: none;
}
.tag-field__input::placeholder {
  color: var(--ink-3);
}
.chip {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  max-width: 100%;
  height: 22px;
  padding: 0 3px 0 8px;
  box-sizing: border-box;
  border-radius: var(--r-xs);
  background: var(--tint-neutral);
  font-size: var(--fs-sm);
}
.chip__text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.chip__remove {
  display: inline-flex;
  padding: 3px;
  border: none;
  border-radius: var(--r-xs);
  background: none;
  color: var(--ink-3);
  cursor: pointer;
}
.chip__remove:hover {
  color: var(--ink);
  background: var(--rule);
}
@media (max-width: 720px) {
  .tag-field__input {
    height: 40px;
    font-size: 16px; /* a phone enlarges the page for smaller type */
  }
}
</style>
