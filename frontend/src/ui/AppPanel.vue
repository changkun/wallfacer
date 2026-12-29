<script setup lang="ts">
// A small panel that opens at a control, for fields and switches that belong to it. For a
// list of commands use AppMenu, to choose one value AppSelect.
import { nextTick, ref, toRef } from 'vue';
import { useLayer } from './layers';
import { usePlace } from './place';
import { isSubmit } from './shortcuts';

const open = defineModel<boolean>('open', { required: true });
const props = withDefaults(defineProps<{
  /** The control that opens it. */
  anchor: HTMLElement | null;
  label: string;
  align?: 'start' | 'end';
  /** It is looked at first, so no field in it takes the focus, which would open the keyboard of a phone. */
  toLookAt?: boolean;
}>(), { align: 'start' });

const panel = ref<HTMLElement | null>(null);
const anchor = toRef(props, 'anchor');
const style = usePlace(anchor, panel, () => open.value, { align: props.align });
useLayer(panel, () => open.value, {
  modal: false, anchor, close: () => { open.value = false; }, initialFocus: () => (props.toLookAt ? panel.value : null),
});

/** What the control belongs to is sent by the same key as from its other fields, which do not hear of keys in here. */
async function onKeydown(e: KeyboardEvent) {
  if (!isSubmit(e)) return;
  e.preventDefault();
  const { key, metaKey, ctrlKey } = e;
  open.value = false;
  await nextTick();
  props.anchor?.dispatchEvent(new KeyboardEvent('keydown', { key, metaKey, ctrlKey, bubbles: true, cancelable: true }));
}
</script>

<template>
  <Teleport to="body">
    <div v-if="open" ref="panel" class="app-panel" role="dialog" :aria-label="label" tabindex="-1" :style="style" @keydown="onKeydown"><slot /></div>
  </Teleport>
</template>

<style scoped>
.app-panel {
  z-index: var(--z-layer);
  box-sizing: border-box;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  border: 1px solid var(--rule);
  border-radius: var(--r-xl);
  background: var(--bg-card);
  box-shadow: var(--sh-pop);
  font-size: var(--fs-base);
  outline: none;
}
</style>
