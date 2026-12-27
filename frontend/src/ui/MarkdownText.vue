<script setup lang="ts">
// What a person or an agent has written, as it reads: Markdown with its
// diagrams drawn. Its HTML is shown as text; see lib/markdown.ts.
import { computed, nextTick, ref, watch } from 'vue';
import { renderMarkdown } from '../lib/markdown';
import { enhanceMermaid } from '../lib/mermaidRender';
import { placeIn, type Inside } from '../lib/paths';

const props = defineProps<{
  text: string;
  /** A person typed it here: each line stays a line, as it was in the field. */
  typed?: boolean;
  /** The folders whose files are named in it. A place such as "main.go:12" is a link then. */
  folders?: string[];
}>();
const emit = defineEmits<{ open: [file: Inside, line: number] }>();
const host = ref<HTMLElement | null>(null);
const html = computed(() => renderMarkdown(props.text, { lines: props.typed, isPlace: (text) => !!placeIn(text, props.folders ?? []) }));

function onClick(e: MouseEvent) {
  const named = (e.target as Element).closest<HTMLElement>('[data-place]')?.dataset.place;
  const place = named && placeIn(named, props.folders ?? []);
  if (!place) return;
  e.preventDefault();
  emit('open', place, place.line);
}
watch(html, async () => {
  await nextTick();
  void enhanceMermaid(host.value);
}, { immediate: true });
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html -->
  <div ref="host" class="prose-content markdown-text" @click="onClick" v-html="html" />
</template>

<style scoped>
.markdown-text {
  min-width: 0;
  overflow-wrap: anywhere;
}
.markdown-text :deep(> :first-child) {
  margin-top: 0;
}
.markdown-text :deep(> :last-child) {
  margin-bottom: 0;
}
</style>
