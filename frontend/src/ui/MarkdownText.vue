<script setup lang="ts">
// What a person or an agent has written, as it reads: Markdown with its
// diagrams and the chips of what it names drawn. Its HTML is shown as text; see lib/markdown.ts.
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import { beforeHalfLink, renderMarkdown } from '../lib/markdown';
import { enhanceMermaid } from './diagram/diagrams';
import { markWide } from './goesOn';
import { useChips } from './named';
import type { Place } from '../lib/paths';

const props = defineProps<{
  text: string;
  /** A person typed it here: each line stays a line, as it was in the field. */
  typed?: boolean;
  /** More of it is still to come. A link that has only begun is not there until it is whole. */
  growing?: boolean;
  /** Finds the file that a name in it means. The name is a link then. */
  find?: (named: string) => Place | null;
}>();
const emit = defineEmits<{ open: [place: Place] }>();
const host = ref<HTMLElement | null>(null);
const html = computed(() => renderMarkdown(props.growing ? beforeHalfLink(props.text) : props.text, { lines: props.typed, isPlace: (text) => !!props.find?.(text) }));
useChips(host, () => html.value);

function onClick(e: MouseEvent) {
  const named = (e.target as Element).closest<HTMLElement>('[data-place]')?.dataset.place;
  const place = named && props.find?.(named);
  if (!place) return;
  e.preventDefault();
  emit('open', place);
}
let leave = () => {};
watch(html, async () => {
  await nextTick();
  void enhanceMermaid(host.value);
  leave();
  leave = markWide(host.value);
}, { immediate: true });
onBeforeUnmount(() => leave());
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
