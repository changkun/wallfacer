<script setup lang="ts">
// The open event, beside its entry in the agenda or in the week, over the page. Mounted for
// one event at a time.
import { computed, onMounted, ref, watch } from 'vue';
import { useLayer } from '../ui/layers';
import { usePlace } from '../ui/place';
import type { Entry } from './entries';

const props = defineProps<{
  /** The part of the page that has the entries. The open one has the class "chosen" there. */
  within: HTMLElement | null;
  /** They can be loaded again while the event is open. */
  entries: Entry[];
  /** What was pressed. An event of several days is on the page more than once. */
  pressed?: HTMLElement;
  /** Whether that part closes the event itself, since a press in it has a meaning of its own. */
  staysWithin?: boolean;
}>();
const emit = defineEmits<{ close: [] }>();

const panel = ref<HTMLElement | null>(null);
const anchor = ref<HTMLElement | null>(null);
function find() {
  const all = [...props.within?.querySelectorAll<HTMLElement>('.chosen') ?? []];
  anchor.value = all.find((el) => el.contains(props.pressed ?? null)) ?? all[0] ?? null;
}
onMounted(() => {
  find();
  // One that a reminder leads to, or that is new, can be further down the list.
  anchor.value?.scrollIntoView?.({ block: 'nearest' });
});
watch(() => [props.entries, props.pressed], find, { flush: 'post' });

const keeps = computed(() => (props.staysWithin ? props.within : anchor.value));
const style = usePlace(anchor, panel, () => true, { beside: true });
useLayer(panel, () => true, { modal: false, anchor: keeps, close: () => emit('close') });
</script>

<template>
  <Teleport to="body"><div ref="panel" class="event-window" :style="style"><slot /></div></Teleport>
</template>

<style scoped>
.event-window {
  z-index: var(--z-layer);
  box-sizing: border-box;
  width: 320px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  border-radius: var(--r-lg);
  box-shadow: var(--sh-pop);
}
</style>
