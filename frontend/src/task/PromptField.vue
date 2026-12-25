<script setup lang="ts">
// What the agent should do, in Markdown. "@" offers the files of the workspace.
import { computed, nextTick, ref, useId } from 'vue';
import { useMentions } from '../chat/useMentions';
import { renderMarkdown } from '../lib/markdown';
import { usePlace } from '../ui/place';

const props = withDefaults(defineProps<{ modelValue: string; rows?: number; placeholder?: string }>(), { rows: 7 });
const emit = defineEmits<{ 'update:modelValue': [string] }>();

const field = ref<HTMLTextAreaElement | null>(null);
const list = ref<HTMLElement | null>(null);
const listId = useId();
const mentions = useMentions({ setValue: (v) => emit('update:modelValue', v) });
const style = usePlace(field, list, () => mentions.open.value, { matchWidth: true });

const reading = ref(false);
const html = computed(() => (reading.value ? renderMarkdown(props.modelValue) : ''));

async function mention() {
  const el = field.value;
  if (!el) return;
  const at = el.selectionStart;
  const sign = at > 0 && !/\s$/.test(props.modelValue.slice(0, at)) ? ' @' : '@';
  emit('update:modelValue', props.modelValue.slice(0, at) + sign + props.modelValue.slice(at));
  await nextTick();
  el.focus();
  el.setSelectionRange(at + sign.length, at + sign.length);
  void mentions.onInput(el);
}
function onInput(e: Event) {
  const el = e.target as HTMLTextAreaElement;
  emit('update:modelValue', el.value);
  void mentions.onInput(el);
}
defineExpose({ focus: () => field.value?.focus(), element: () => field.value });
</script>

<template>
  <div class="prompt-field">
    <div v-if="reading" class="field prompt-field__read prose-content" tabindex="0" aria-label="The prompt as it reads" v-html="html" />
    <textarea
      v-else ref="field" class="field prompt-field__write" :rows="rows" :value="modelValue" :placeholder="placeholder" aria-label="What the agent should do"
      :aria-controls="mentions.open.value ? listId : undefined" @input="onInput" @keydown="mentions.onKeydown($event, field!)" @blur="mentions.close()"
    />
    <div class="prompt-field__tools">
      <button type="button" class="btn sm ghost" :disabled="reading" title="Name a file of the workspace (@)" @click="mention">@ File</button>
      <button type="button" class="btn sm ghost" :disabled="!modelValue.trim()" :aria-pressed="reading" @click="reading = !reading">{{ reading ? 'Edit' : 'Preview' }}</button>
      <slot />
    </div>
    <Teleport to="body">
      <ul v-if="mentions.open.value" :id="listId" ref="list" class="mention-list" role="listbox" aria-label="Files" :style="style">
        <li
          v-for="(file, i) in mentions.items.value" :key="file" role="option" :class="{ at: i === mentions.activeIndex.value }"
          :aria-selected="i === mentions.activeIndex.value" @mousedown.prevent="mentions.choose(field!, file)" @pointermove="mentions.activeIndex.value = i"
        >{{ file }}</li>
      </ul>
    </Teleport>
  </div>
</template>

<style scoped>
.prompt-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.prompt-field__write {
  font-size: var(--fs-md);
  line-height: 1.5;
}
.prompt-field__read {
  min-height: 120px;
  max-height: 50vh;
  overflow-y: auto;
}
.prompt-field__tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.mention-list {
  z-index: var(--z-layer);
  margin: 0;
  padding: 4px;
  max-height: 240px;
  overflow-y: auto;
  list-style: none;
  background: var(--bg-card);
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  box-shadow: var(--sh-pop);
}
.mention-list > li {
  overflow: hidden;
  padding: 5px 8px;
  border-radius: var(--r-sm);
  font: 12px / 1.4 var(--font-mono);
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
}
.mention-list > li.at {
  background: var(--bg-sunk);
}
</style>
