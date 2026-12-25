<script setup lang="ts">
// What a person or an agent has written, as it reads: Markdown with its
// diagrams drawn. Its HTML is shown as text; see lib/markdown.ts.
import { computed, nextTick, ref, watch } from 'vue';
import { renderMarkdown } from '../lib/markdown';
import { enhanceMermaid } from '../lib/mermaidRender';

const props = defineProps<{
  text: string;
  /** A person typed it here: each line stays a line, as it was in the field. */
  typed?: boolean;
}>();
const host = ref<HTMLElement | null>(null);
const html = computed(() => renderMarkdown(props.text, props.typed));
watch(html, async () => {
  await nextTick();
  void enhanceMermaid(host.value);
}, { immediate: true });
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html -->
  <div ref="host" class="prose-content markdown-text" v-html="html" />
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
