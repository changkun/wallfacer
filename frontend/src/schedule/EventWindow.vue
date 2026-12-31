<script setup lang="ts">
// The open event: beside its entry in the list or in the week, over the page, and on a
// phone a sheet at the foot. Mounted for one event at a time.
import { computed, onMounted, ref, watch } from 'vue';
import { useMedia } from '../lib/useSize';
import AppDialog from '../ui/AppDialog.vue';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import { usePlace } from '../ui/place';
import type { Entry } from './entries';

const props = defineProps<{
  title: string;
  /** One line under the title. */
  when: string;
  /** The part of the page that has the entries. The open one has the class "chosen" there, and in a wide row its words have "chosen-words". */
  within: HTMLElement | null;
  /** They can be loaded again while the event is open. */
  entries: Entry[];
  /** What was pressed. An event of several days is on the page more than once. */
  pressed?: HTMLElement;
  /** Whether that part closes the event itself, since a press in it has a meaning of its own. */
  staysWithin?: boolean;
}>();
const emit = defineEmits<{ close: [] }>();

/** As wide as a small dialog that lies at the foot. */
const phone = useMedia('(max-width: 720px)');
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

/** Beside the words and not at the end of the row, which would leave no room for it. */
const beside = computed(() => anchor.value?.querySelector<HTMLElement>('.chosen-words') ?? anchor.value);
const keeps = computed(() => (props.staysWithin ? props.within : anchor.value));
/** The field for the text of a task, which one of the switches adds at the end. */
const FIELD = 132;
const style = usePlace(beside, panel, () => !phone.value, { beside: true, room: FIELD });
useLayer(panel, () => !phone.value, { modal: false, anchor: keeps, close: () => emit('close') });
</script>

<template>
  <AppDialog v-if="phone" open :title="title" @close="emit('close')">
    <template #head-actions><slot name="actions" /></template>
    <aside :aria-label="title"><p class="event-window__when">{{ when }}</p><slot /></aside>
  </AppDialog>
  <Teleport v-else to="body">
    <div ref="panel" class="event-window" :style="style">
      <aside class="event-window__card" :aria-label="title">
        <header class="event-window__head">
          <h2 class="event-window__title">{{ title }}</h2>
          <slot name="actions" />
          <button type="button" class="icon-btn sm" title="Close" aria-label="Close event" @click="emit('close')"><AppIcon name="close" :size="14" /></button>
        </header>
        <p class="event-window__when">{{ when }}</p>
        <slot />
      </aside>
    </div>
  </Teleport>
</template>

<style scoped>
.event-window {
  z-index: var(--z-layer);
  box-sizing: border-box;
  width: 360px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  border-radius: var(--r-lg);
  box-shadow: var(--sh-pop);
}
.event-window__card {
  padding: 14px 16px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.event-window__head {
  display: flex;
  align-items: flex-start;
  gap: 2px;
}
/* The cross, and not the button around it, ends where the values of the rows do. */
.event-window__head > :last-child {
  margin-right: -5px;
}
.event-window__title {
  flex: 1;
  min-width: 0;
  margin: 0;
  padding-right: 6px;
  font-size: var(--fs-lg);
  font-weight: var(--fw-strong);
  line-height: 24px;
  overflow-wrap: anywhere;
}
.event-window__when {
  margin: 0 0 10px;
  line-height: 24px;
  color: var(--ink-3);
}
</style>
