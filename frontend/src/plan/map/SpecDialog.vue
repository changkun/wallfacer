<script setup lang="ts">
// The text of a spec, over the graph.
import { computed, nextTick, ref, watch } from 'vue';
import { renderDocument } from '../../lib/markdown';
import { enhanceMermaid } from '../../ui/diagram/diagrams';
import { nameOf } from '../specStatus';
import { specText, withoutTitle } from '../specText';
import { useSpecFile } from '../useSpecFile';
import type { Spec } from '../../stores/specs';
import AppDialog from '../../ui/AppDialog.vue';
import { useWideTables } from '../../ui/goesOn';
import LoadState from '../../ui/LoadState.vue';
import { useChips } from '../../ui/named';

const props = defineProps<{ spec: Spec }>();
const emit = defineEmits<{ close: []; discuss: []; plan: [] }>();

const text = useSpecFile(props.spec.workspace, props.spec.path);
const body = computed(() => withoutTitle(specText(text.data.value ?? '').body));

const html = computed(() => renderDocument(body.value));

const host = ref<HTMLElement | null>(null);
useChips(host, () => html.value);
watch(body, async () => {
  await nextTick();
  void enhanceMermaid(host.value);
});
useWideTables(host, () => body.value);
</script>

<template>
  <AppDialog open :title="nameOf(spec)" :description="spec.path" size="wide" @close="emit('close')">
    <LoadState :of="text" failed="The spec could not be loaded." :is-empty="() => !body.trim()">
      <!-- eslint-disable-next-line vue/no-v-html -->
      <div ref="host" class="prose-content spec-text" v-html="html" />
      <template #empty><p class="spec-none">No text yet.</p></template>
    </LoadState>
    <template #foot>
      <button type="button" class="btn ghost" @click="emit('discuss')">Discuss</button>
      <button type="button" class="btn" @click="emit('plan')">Open</button>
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
