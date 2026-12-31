<script setup lang="ts">
// The edge of a pane. It is pulled, or moved with the arrow keys, and a double click gives the pane its
// usual size. It is wider than the line that it shows: --reach-before and --reach-after are how far it
// goes on both sides of the edge. --line-ends is what the line leaves free at round corners.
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
    @pointerdown="edge.pull" @dblclick="edge.reset" @keydown="onKeydown"
  />
</template>

<style scoped>
.pane-edge {
  position: relative;
  flex: none;
  z-index: 2;
  width: calc(var(--reach-before, 3px) + var(--reach-after, 4px));
  margin: 0 calc(-1 * var(--reach-after, 4px)) 0 calc(-1 * var(--reach-before, 3px));
  outline: none;
  cursor: col-resize;
  touch-action: none;
  -webkit-user-select: none;
  user-select: none;
}
.pane-edge--flat {
  width: auto;
  height: calc(var(--reach-before, 3px) + var(--reach-after, 4px));
  margin: calc(-1 * var(--reach-before, 3px)) 0 calc(-1 * var(--reach-after, 4px));
  cursor: row-resize;
}
/* It lies on the hairline of the pane. */
.pane-edge::after {
  content: "";
  position: absolute;
  inset: var(--line-ends, 0px) auto var(--line-ends, 0px) calc(var(--reach-before, 3px) - 1px);
  width: 2px;
  transition: background-color var(--dur-hover);
}
.pane-edge--flat::after {
  inset: calc(var(--reach-before, 3px) - 1px) 0 auto;
  width: auto;
  height: 2px;
}
.pane-edge:hover::after {
  background: var(--ink-4);
}
.pane-edge:focus-visible::after {
  background: var(--ink-3);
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
