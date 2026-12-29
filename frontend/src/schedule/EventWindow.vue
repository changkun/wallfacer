<script setup lang="ts">
// The open event: beside its entry in the agenda or in the week, over the page, and on a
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

const keeps = computed(() => (props.staysWithin ? props.within : anchor.value));
const style = usePlace(anchor, panel, () => !phone.value, { beside: true });
useLayer(panel, () => !phone.value, { modal: false, anchor: keeps, close: () => emit('close') });
</script>

<template>
  <AppDialog v-if="phone" open :title="title" :description="when" @close="emit('close')">
    <template #head-actions><slot name="actions" /></template>
    <aside :aria-label="title"><slot /></aside>
  </AppDialog>
  <Teleport v-else to="body">
    <div ref="panel" class="event-window" :style="style">
      <aside class="event-window__card" :aria-label="title">
        <header class="event-window__head">
          <div>
            <h2 class="event-window__title">{{ title }}</h2>
            <p class="event-window__when">{{ when }}</p>
          </div>
          <slot name="actions" />
          <button type="button" class="icon-btn sm" title="Close" aria-label="Close event" @click="emit('close')"><AppIcon name="close" :size="14" /></button>
        </header>
        <slot />
      </aside>
    </div>
  </Teleport>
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
.event-window__card {
  padding: 14px 16px 16px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.event-window__head {
  display: flex;
  align-items: flex-start;
  gap: 2px;
  margin-bottom: 12px;
}
.event-window__head > div {
  flex: 1;
  min-width: 0;
}
.event-window__title {
  margin: 1px 0 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  overflow-wrap: anywhere;
}
.event-window__when {
  margin: 2px 0 0;
  font-size: var(--fs-base);
  color: var(--ink-3);
}
</style>
