<script setup lang="ts">
// The edge of a pane. It is pulled, or moved with the arrow keys.
import type { Edge } from './pull';
import { t } from '../i18n';

const props = withDefaults(defineProps<{ edge: Edge; label?: string }>(), { label: t('List width') });

function onKeydown(e: KeyboardEvent) {
  const at = (props.edge.upright ? ['ArrowLeft', 'ArrowRight'] : ['ArrowUp', 'ArrowDown']).indexOf(e.key);
  if (at < 0) return;
  e.preventDefault();
  props.edge.step(at ? 1 : -1);
}
</script>

<template>
  <div
    class="pane-edge" :class="{ 'pane-edge--flat': !edge.upright }" role="separator" :aria-orientation="edge.upright ? 'vertical' : 'horizontal'" :aria-label="label" tabindex="0"
    :aria-valuenow="edge.size.value" :aria-valuemin="edge.least" :aria-valuemax="edge.most()"
    @pointerdown="edge.pull" @keydown="onKeydown"
  />
</template>

<style scoped>
.pane-edge {
  position: relative;
  flex: none;
  z-index: 2;
  width: 7px;
  margin: 0 -4px 0 -3px;
  cursor: col-resize;
  touch-action: none;
  transition: background-color var(--dur-hover);
}
.pane-edge--flat {
  width: auto;
  height: 7px;
  margin: -3px 0 -4px;
  cursor: row-resize;
}
.pane-edge:hover,
.pane-edge:focus-visible {
  outline: none;
  background: var(--rule-2);
}
/* A finger needs more room than there is to see. */
@media (pointer: coarse) {
  .pane-edge::before {
    content: "";
    position: absolute;
    inset: 0 -9px;
  }
  .pane-edge--flat::before {
    inset: -9px 0;
  }
}
</style>
