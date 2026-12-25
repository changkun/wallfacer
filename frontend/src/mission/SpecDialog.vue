<script setup lang="ts">
// The text of a spec, over the graph.
import { computed, nextTick, ref, watch } from 'vue';
import { api } from '../api/client';
import { renderDocument, stripFirstHeading } from '../lib/markdown';
import { enhanceMermaid } from '../lib/mermaidRender';
import AppDialog from '../ui/AppDialog.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { findSpec } from './specActions';

const props = defineProps<{ path: string; name: string }>();
const emit = defineEmits<{ close: []; discuss: []; plan: [] }>();

const text = useResource(async (signal) => {
  const { spec } = await findSpec(props.path, signal);
  const query = new URLSearchParams({ path: `${spec.workspace}/${spec.path}`, workspace: spec.workspace ?? '' });
  return api<string>('GET', `/api/explorer/file?${query}`, undefined, signal);
});
/** Without the fields at its head, and without the title, which the dialog has. */
const body = computed(() => stripFirstHeading((text.data.value ?? '').replace(/^---\r?\n[\s\S]*?\r?\n---\r?\n/, '').trimStart()));

const host = ref<HTMLElement | null>(null);
watch(body, async () => {
  await nextTick();
  void enhanceMermaid(host.value);
});
</script>

<template>
  <AppDialog open :title="name" :description="path" size="wide" @close="emit('close')">
    <LoadState :of="text" failed="The spec could not be loaded." :is-empty="() => !body.trim()">
      <!-- eslint-disable-next-line vue/no-v-html -->
      <div ref="host" class="prose-content spec-text" v-html="renderDocument(body)" />
      <template #empty><p class="spec-none">This spec has no text yet.</p></template>
    </LoadState>
    <template #foot>
      <button type="button" class="btn ghost" @click="emit('discuss')">Discuss</button>
      <button type="button" class="btn" @click="emit('plan')">Open in Plan</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.spec-text {
  overflow-wrap: anywhere;
}
.spec-text :deep(> :first-child) {
  margin-top: 0;
}
.spec-none {
  margin: 0;
  color: var(--ink-3);
}
</style>
