<script setup lang="ts">
// A dialog: a title, a body that scrolls, and a foot with its buttons. It owns
// the backdrop, the focus and the ways to leave; its content owns the rest.
//
// Escape, the close button and a press on the backdrop all go through
// beforeClose. A dialog that holds text the person typed gives one, and asks
// before the text is lost.
//
// The slot title is for one that is more than words, such as a button that changes what is shown.
//
// On a phone a small one and a sheet lie at the foot of the window, as high as what is in them,
// with the page in sight above. A full one is a page there, with the way back at the left.
import { computed, ref, useId } from 'vue';
import AppIcon from './AppIcon.vue';
import { useFootPlace } from './foot';
import FootPlace from './FootPlace.vue';
import { dialogUnder, isReplaced, useLayer } from './layers';
import { vFade } from './motion';
import { useKeyboard } from '../lib/keyboard';
import { useMedia } from '../lib/useSize';

const props = withDefaults(defineProps<{
  open: boolean;
  title: string;
  /** One line under the title. */
  description?: string;
  size?: 'small' | 'wide' | 'full';
  /** A wide one that is a sheet on a phone, and not the whole window. */
  sheet?: boolean;
  /** One sheet on which the person writes (styles/sheet.css). It grows downwards, and on a phone upwards, so that the field stays where it is. */
  paper?: boolean;
  /** The content reaches the edges and scrolls by itself. */
  flush?: boolean;
  beforeClose?: () => boolean | Promise<boolean>;
  /** Where typing goes at first: by itself the first field, or in a full dialog the dialog. */
  initialFocus?: () => HTMLElement | null | undefined;
}>(), { size: 'small' });
const emit = defineEmits<{ close: [] }>();

const { foot, room } = useFootPlace();
const panel = ref<HTMLElement | null>(null);
const titleId = useId();
const small = useMedia('(max-width: 720px)');
/** What the keyboard of a phone covers of the sheet, whose line at the foot stands above it. */
const { up, covers } = useKeyboard();
const seen = computed(() => (props.paper && up.value ? { '--covered': `${covers.value}px`, '--foot-room': '0px' } : undefined));
const isPage = computed(() => props.size === 'full' && small.value);

async function close() {
  if (props.beforeClose && !(await props.beforeClose())) return;
  emit('close');
}

const firstField = () => (props.size === 'full' ? null : panel.value?.querySelector<HTMLElement>('.dialog-body :is(input, textarea, select, [contenteditable="true"]):not([disabled], [type="hidden"])'));
useLayer(panel, () => props.open, { modal: true, dialog: true, close, initialFocus: () => props.initialFocus?.() ?? firstField() ?? panel.value });
const replaced = computed(() => isReplaced(panel));
const second = computed(() => props.open && !!dialogUnder(panel));
defineExpose({ close });
</script>

<template>
  <Teleport to="body">
    <!-- mousedown, not click: a text selection that ends on the backdrop is no wish to leave. -->
    <div v-if="open" v-fade class="app-dialog modal-overlay" :class="{ 'is-replaced': replaced, 'is-second': second }" :style="seen" @mousedown.self="close">
      <div
        ref="panel" class="dialog" :class="[`app-dialog--${size}`, { 'is-sheet': sheet || size === 'small', 'is-paper': paper }]" :style="room"
        role="dialog" aria-modal="true" :aria-labelledby="titleId" tabindex="-1"
      >
        <header class="dialog-head">
          <div v-if="isPage" class="dialog-head__side"><button type="button" class="icon-btn" aria-label="Back" title="Back" @click="close"><AppIcon name="back" /></button></div>
          <div class="dialog-head__main">
            <slot name="above-title" />
            <h2 :id="titleId" class="dialog-title" :title="$slots.title ? undefined : title"><slot name="title">{{ title }}</slot></h2>
            <p v-if="description" class="dialog-sub">{{ description }}</p>
          </div>
          <div v-if="!isPage || $slots['head-actions']" class="dialog-head__side">
            <slot name="head-actions" />
            <button v-if="!isPage" type="button" class="icon-btn" aria-label="Close" @click="close"><AppIcon name="close" /></button>
          </div>
        </header>
        <div class="dialog-body" :class="{ 'app-dialog__flush': flush, 'app-dialog__paper': paper }"><slot /></div>
        <footer v-if="$slots.foot" class="dialog-foot"><slot name="foot" /></footer>
        <FootPlace :of="foot" />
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
/* The page is dimmed once, by the first dialog. */
.app-dialog.is-second {
  background: none;
}
/* It must still take the focus when the other one gives it back. */
.app-dialog.is-replaced > .dialog {
  opacity: 0;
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
.app-dialog--full .dialog-title {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  overflow-wrap: anywhere;
}
.app-dialog__flush {
  padding: 0;
  overflow: hidden;
}
.app-dialog__paper {
  --sheet-side: 20px;
  display: flex;
  flex-direction: column;
  padding: 0 var(--sheet-side) 14px;
}
.app-dialog:has(> .is-paper) {
  align-items: flex-start;
  padding-top: 14vh;
}
.is-paper {
  max-height: 80vh;
}
@media (max-width: 720px) {
  .app-dialog {
    padding: 0;
    align-items: flex-end;
  }
  .dialog:not(.is-sheet) {
    height: 100dvh;
    max-height: none;
    border-radius: 0;
  }
  /* It lies on the page with a little of that around it, as round as the corners of the phone. */
  .is-sheet {
    --around: 8px;
    --foot-room: 0px; /* the mark of the system is below the sheet */
    --foot-below: 12px;
    width: calc(100% - 2 * var(--around));
    max-width: none;
    max-height: calc(94dvh - var(--around));
    margin: 0 var(--around) max(var(--around), calc(env(safe-area-inset-bottom, 0px) - var(--around)));
    border-radius: var(--r-sheet);
    overflow: visible;
  }
  /* The last part of it has the corners, since what scrolls is cut off there and not by the sheet. */
  .is-sheet > :is(.dialog-body, .dialog-foot):nth-last-child(2) {
    border-end-start-radius: inherit;
    border-end-end-radius: inherit;
  }
  .app-dialog:has(> .is-paper) {
    align-items: flex-end;
    padding: 0 0 var(--covered, 0px);
  }
  .app-dialog__paper {
    padding-bottom: 0;
  }
  .is-paper {
    max-height: calc(94dvh - var(--covered, 0px));
  }
}
@media (max-width: 860px) {
  .app-dialog .dialog-foot,
  .app-dialog .dialog-body:not(.app-dialog__flush, .app-dialog__paper, :has(+ .dialog-foot)) {
    padding-bottom: calc(16px + var(--foot-room));
  }
}
</style>
