<script setup lang="ts">
// The threads beside the text, each at the height of its lines.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { SpecCommentThread } from '../api/types';
import { blockAt, blocksOf } from './textLines';
import { stacked } from './threads';
import ThreadCard from './ThreadCard.vue';

const props = defineProps<{
  /** The rendered text. */
  root: HTMLElement;
  threads: SpecCommentThread[];
  open: string;
  /** The line of a comment that is being written, in the slot. */
  writingAt?: number;
}>();
const emit = defineEmits<{ toggle: [id: string] }>();

/** Room for what is above the cards. */
const TOP = 38;
const NEW = 'new';
const margin = ref<HTMLElement | null>(null);
const wanted = ref(new Map<string, number>());
const heights = ref(new Map<string, number>());

function measure() {
  const blocks = blocksOf(props.root);
  const top = props.root.getBoundingClientRect().top;
  const at = (line: number) => (blockAt(blocks, line)?.el.getBoundingClientRect().top ?? top) - top;
  const places = new Map(props.threads.map((t) => [t.id, at(t.line)]));
  if (props.writingAt !== undefined) places.set(NEW, at(props.writingAt) - 1);
  wanted.value = places;
  heights.value = new Map([...margin.value?.querySelectorAll<HTMLElement>('[data-card]') ?? []].map((el) => [el.dataset.card!, el.offsetHeight]));
}
const tops = computed(() => stacked([...wanted.value].map(([id, top]) => ({ id, top, height: heights.value.get(id) ?? 60 })), TOP));
const place = (id: string) => ({ top: `${tops.value.get(id) ?? TOP}px` });

// A diagram that is drawn, a card that opens and a wider window all move things.
let observer: ResizeObserver | undefined;
async function follow() {
  await nextTick();
  observer?.disconnect();
  observer?.observe(props.root);
  for (const card of margin.value?.querySelectorAll('[data-card]') ?? []) observer?.observe(card);
  measure();
}
onMounted(() => {
  if (typeof ResizeObserver !== 'undefined') observer = new ResizeObserver(measure);
  void follow();
});
onBeforeUnmount(() => observer?.disconnect());
watch(() => [props.root, props.threads, props.writingAt], follow);
</script>

<template>
  <div ref="margin" class="margin">
    <div v-if="writingAt !== undefined" class="margin__card" :data-card="NEW" :style="place(NEW)"><slot /></div>
    <div v-for="thread in threads" :key="thread.id" class="margin__card" :data-card="thread.id" :style="place(thread.id)">
      <ThreadCard :thread="thread" :open="open === thread.id" @toggle="emit('toggle', thread.id)" />
    </div>
  </div>
</template>

<style scoped>
.margin {
  position: absolute;
  inset: 0;
}
.margin__card {
  position: absolute;
  right: 0;
  left: 0;
}
</style>
