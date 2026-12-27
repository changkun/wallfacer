<script lang="ts">
export interface Lost {
  id: string;
  /** Empty where the page says it. */
  path: string;
  /** What they said when the comment was written. */
  lines: string;
  resolved: boolean;
}
</script>

<script setup lang="ts" generic="T extends Lost">
// The comments whose lines are not there any more, each with what the lines said.
import { computed, nextTick, ref, watch } from 'vue';
import { plural } from '../lib/format';

const props = defineProps<{ of: T[]; /** The one to show. */ target?: string }>();
defineSlots<{ default(props: { of: T }): unknown }>();

const all = ref(false);
const resolved = computed(() => props.of.filter((l) => l.resolved).length);
const list = computed(() => (all.value ? props.of : props.of.filter((l) => !l.resolved)));

const root = ref<HTMLElement | null>(null);
watch(() => props.target, async (id) => {
  await nextTick();
  if (id) [...root.value?.children ?? []].find((el) => (el as HTMLElement).dataset.comment === id)?.scrollIntoView({ block: 'center' });
}, { immediate: true, flush: 'post' });
</script>

<template>
  <ul v-if="list.length" ref="root" class="lost" aria-label="Comments on lines that are not there any more">
    <li v-for="l in list" :key="l.id" :data-comment="l.id">
      <p v-if="l.path" class="path-line" :title="l.path">{{ l.path }}</p>
      <pre>{{ l.lines }}</pre>
      <slot :of="l" />
    </li>
  </ul>
  <button v-if="resolved && !all" type="button" class="btn quiet lost__more" @click="all = true">Show {{ plural(resolved, 'resolved comment') }} on lines that are gone</button>
</template>

<style scoped>
.lost {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.lost p {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.lost pre {
  max-height: 120px;
  margin: 4px 0 6px;
  padding: 6px 12px;
  overflow: auto;
  border-radius: var(--r-sm);
  background: var(--bg-sunk);
  font: 11.5px / 1.6 var(--font-mono);
}
.lost__more {
  align-self: flex-start;
}
</style>
