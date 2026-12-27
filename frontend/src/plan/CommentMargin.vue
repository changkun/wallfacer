<script setup lang="ts">
// The threads beside the text, each at the height of its lines.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import CommentCard from '../comments/CommentCard.vue';
import { blockAt, blocksOf } from './textLines';
import { stacked, type Beside } from './threads';

const props = defineProps<{
  /** The rendered text. */
  root: HTMLElement;
  threads: Beside[];
  open: string;
  /** The line of a comment that is being written, in the slot. */
  writingAt?: number;
  /** What else there is to know of a thread. */
  note: (of: Beside) => string | undefined;
}>();
const emit = defineEmits<{ toggle: [id: string] }>();

/** Room for what is above the cards. */
const TOP = 72;
const NEW = 'new';
const margin = ref<HTMLElement | null>(null);
const wanted = ref(new Map<string, number>());
const heights = ref(new Map<string, number>());

function measure() {
  const blocks = blocksOf(props.root);
  const top = props.root.getBoundingClientRect().top;
  const at = (line: number) => (blockAt(blocks, line)?.el.getBoundingClientRect().top ?? top) - top;
  const places = new Map(props.threads.map((t) => [t.id, at(t.from)]));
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
    <div v-for="t in threads" :key="t.id" class="margin__card" :data-card="t.id" :style="place(t.id)">
      <CommentCard about="" row :thread="t.thread" :note="note(t)" :open="open === t.id" @update:open="emit('toggle', t.id)" />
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
