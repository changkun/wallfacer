<script setup lang="ts">
// A dialog: a title, a body that scrolls, and a foot with its buttons. It owns
// the backdrop, the focus and the ways to leave; its content owns the rest.
//
// Escape, the close button and a press on the backdrop all go through
// beforeClose. A dialog that holds text the person typed gives one, and asks
// before the text is lost.
import { ref, useId } from 'vue';
import AppIcon from './AppIcon.vue';
import { useLayer } from './layers';

const props = withDefaults(defineProps<{
  open: boolean;
  title: string;
  /** One line under the title. */
  description?: string;
  size?: 'small' | 'wide' | 'full';
  beforeClose?: () => boolean | Promise<boolean>;
  initialFocus?: () => HTMLElement | null | undefined;
}>(), { size: 'small' });
const emit = defineEmits<{ close: [] }>();

const panel = ref<HTMLElement | null>(null);
const titleId = useId();

async function close() {
  if (props.beforeClose && !(await props.beforeClose())) return;
  emit('close');
}

useLayer(panel, () => props.open, { modal: true, close, initialFocus: () => props.initialFocus?.() });
defineExpose({ close });
</script>

<template>
  <Teleport to="body">
    <!-- mousedown, not click: a text selection that ends on the backdrop is no wish to leave. -->
    <div v-if="open" class="app-dialog modal-overlay" @mousedown.self="close">
      <div
        ref="panel" class="dialog" :class="`app-dialog--${size}`"
        role="dialog" aria-modal="true" :aria-labelledby="titleId" tabindex="-1"
      >
        <header class="dialog-head">
          <div class="dialog-head__main">
            <slot name="above-title" />
            <h2 :id="titleId" class="dialog-title">{{ title }}</h2>
            <p v-if="description" class="dialog-sub">{{ description }}</p>
          </div>
          <slot name="head-actions" />
          <button type="button" class="icon-btn" aria-label="Close" @click="close"><AppIcon name="close" /></button>
        </header>
        <slot name="tabs" />
        <div class="dialog-body"><slot /></div>
        <footer v-if="$slots.foot" class="dialog-foot"><slot name="foot" /></footer>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.app-dialog {
  position: fixed;
  inset: 0;
  z-index: var(--z-layer);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}
.app-dialog--wide {
  max-width: 720px;
}
.app-dialog--full {
  max-width: 1440px;
  height: min(92vh, 1100px);
  max-height: none;
}
.dialog:focus {
  outline: none;
}
@media (max-width: 720px) {
  .app-dialog {
    padding: 0;
    align-items: flex-end;
  }
  .app-dialog--wide,
  .app-dialog--full {
    height: 100dvh;
    max-height: none;
    border-radius: 0;
  }
}
</style>
