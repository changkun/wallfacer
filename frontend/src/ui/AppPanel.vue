<script setup lang="ts">
// A small panel that opens at a control, for fields and switches that belong to it. For a
// list of commands use AppMenu, to choose one value AppSelect.
import { ref, toRef } from 'vue';
import { useLayer } from './layers';
import { usePlace } from './place';

const open = defineModel<boolean>('open', { required: true });
const props = withDefaults(defineProps<{
  /** The control that opens it. */
  anchor: HTMLElement | null;
  label: string;
  align?: 'start' | 'end';
}>(), { align: 'start' });

const panel = ref<HTMLElement | null>(null);
const anchor = toRef(props, 'anchor');
const style = usePlace(anchor, panel, () => open.value, { align: props.align });
useLayer(panel, () => open.value, { modal: false, anchor, close: () => { open.value = false; } });
</script>

<template>
  <Teleport to="body">
    <div v-if="open" ref="panel" class="app-panel" role="dialog" :aria-label="label" tabindex="-1" :style="style"><slot /></div>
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
