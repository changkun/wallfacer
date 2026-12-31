<script setup lang="ts">
// The search over the whole console, from the moment it is opened until it is
// closed. The field keeps the focus: the arrows move through the rows and the
// types while the text can still be changed. On a phone the field is at the foot,
// above the keyboard, and the types come with the first letter.
import { computed, nextTick, ref, watch } from 'vue';
import { useKeyboard } from '../lib/keyboard';
import { PHONE, useMedia } from '../lib/useSize';
import { isComposing } from '../ui/composing';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import LoadingLines from '../ui/LoadingLines.vue';
import { vFade } from '../ui/motion';
import { matches } from '../ui/shortcuts';
import { useUiStore } from '../stores/ui';
import type { PaletteRow as Row } from './palette';
import PaletteRow from './PaletteRow.vue';
import PaletteTypes from './PaletteTypes.vue';
import { usePaletteRows, type PaletteType } from './usePaletteRows';

const ui = useUiStore();

const text = ref(ui.paletteSeed);
ui.paletteSeed = '';
const type = ref<PaletteType>('all');
const panel = ref<HTMLElement | null>(null);
const field = ref<HTMLInputElement | null>(null);
const list = ref<HTMLElement | null>(null);
const types = ref<InstanceType<typeof PaletteTypes> | null>(null);

const phone = useMedia(PHONE);
const { covers } = useKeyboard();
const close = () => { ui.showPalette = false; };
useLayer(panel, () => true, { modal: true, close, initialFocus: () => field.value });

const { query, groups, problems, looking, nothing } = usePaletteRows(text, type);
const words = computed(() => query.value.split(/\s+/));

// --- The row that is selected ------------------------------------------------------

const picked = ref('');
/** The row whose menu is open. */
const menuOf = ref('');
const rows = computed(() => groups.value.flatMap((g) => g.rows));
const row = computed(() => rows.value.find((r) => r.id === picked.value) ?? rows.value[0]);
const domId = (r: Row | undefined) => (r ? `palette-${r.id}` : undefined);

watch([query, type], () => {
  picked.value = '';
  if (list.value) list.value.scrollTop = 0;
});

async function move(step: number) {
  if (!row.value) return;
  const at = rows.value.indexOf(row.value);
  picked.value = rows.value[(at + step + rows.value.length) % rows.value.length].id;
  await nextTick();
  list.value?.querySelector('[aria-selected="true"]')?.scrollIntoView?.({ block: 'nearest' });
}
/** The pointer selects, but not on its way to the menu of another row. */
function point(r: Row) {
  if (!menuOf.value) picked.value = r.id;
}
function setMenu(r: Row, open: boolean) {
  menuOf.value = open ? r.id : '';
  if (open) picked.value = r.id;
}

/** Closes first, so that what opens next gives the focus back to the page. */
async function run(what: { run: () => unknown } | undefined) {
  if (!what) return;
  close();
  await nextTick();
  void what.run();
}

// --- Keys of the field ---------------------------------------------------------------

/** Whether ← or → would leave the caret where it is, so that the key is free for the types. */
function atEnd(key: string): boolean {
  const { selectionStart, selectionEnd, value } = field.value!;
  return selectionStart === selectionEnd && selectionStart === (key === 'ArrowLeft' ? 0 : value.length);
}

function onKey(e: KeyboardEvent) {
  if (isComposing(e)) return;
  if (matches('searchActions', e)) {
    if (row.value?.more?.length) setMenu(row.value, true);
  } else if (e.shiftKey || e.altKey || e.ctrlKey || e.metaKey) return;
  else if (e.key === 'ArrowDown') void move(1);
  else if (e.key === 'ArrowUp') void move(-1);
  else if (e.key === 'Enter') void run(row.value);
  else if ((e.key === 'ArrowLeft' || e.key === 'ArrowRight') && atEnd(e.key)) types.value?.step(e.key === 'ArrowLeft' ? -1 : 1);
  else return;
  e.preventDefault();
}
/** A press anywhere in the panel leaves the focus, and with it the typing, in the field. */
function keepFocus(e: MouseEvent) {
  if (e.target !== field.value) e.preventDefault();
}
</script>

<template>
  <Teleport to="body">
    <div v-fade class="modal-overlay palette" @mousedown.self="close">
      <div ref="panel" class="pop palette-panel" :class="{ 'above-keyboard': covers }" role="dialog" aria-modal="true" aria-label="Search" tabindex="-1" :style="covers ? { paddingBottom: `${covers}px` } : undefined" @mousedown="keepFocus">
        <header class="palette-head">
          <div class="palette-top">
            <input
              ref="field" v-model="text" type="text" class="palette-field" role="combobox" aria-expanded="true" aria-haspopup="grid"
              aria-controls="palette-rows" aria-autocomplete="list" :aria-activedescendant="domId(row)" aria-label="Search" placeholder="Search"
              autocomplete="off" spellcheck="false" @keydown="onKey"
            >
            <button type="button" class="icon-btn palette-close" aria-label="Close" title="Close" @click="close"><AppIcon name="close" /></button>
          </div>
          <PaletteTypes v-if="!phone || query || type !== 'all'" ref="types" v-model="type" />
        </header>
        <div ref="list" class="palette-body">
          <div id="palette-rows" role="grid" aria-label="Results">
            <div v-for="g in groups" :key="g.title" class="palette-group" role="rowgroup" :aria-label="g.title">
              <div class="eyebrow palette-heading">{{ g.title }}<template v-if="g.of"> · {{ g.rows.length }} of {{ g.of }}</template></div>
              <PaletteRow
                v-for="r in g.rows" :id="domId(r)" :key="r.id" :row="r" :selected="r === row" :words="words" :bare="phone" :menu-open="menuOf === r.id"
                @update:menu-open="setMenu(r, $event)" @run="run" @mousemove="point(r)"
              />
            </div>
          </div>
          <LoadingLines v-if="looking" class="palette-looking" />
          <p v-else-if="nothing" class="palette-note" role="status">{{ nothing }}</p>
          <p v-for="p in problems" :key="p" class="palette-note" role="alert">{{ p }}</p>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.palette {
  /* From the edge of the panel to the text in all of its parts. A selected row
     reaches beyond the text by its own padding. */
  --palette-inset: 16px;
  --palette-reach: var(--row-reach);
  position: fixed;
  inset: 0;
  z-index: var(--z-layer);
  display: flex;
  align-items: flex-start;
  justify-content: center;
  padding: 12vh 16px 16px;
}
/* One height for every text and type, so that nothing jumps while typing. */
.palette-panel {
  width: min(720px, 100%); /* all types beside each other, in every language */
  height: min(70dvh, 560px);
}
.palette-head {
  flex: none;
  padding: 8px var(--palette-inset);
  border-bottom: 1px solid var(--rule);
}
.palette-top {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
}
.palette-field {
  flex: 1;
  min-width: 0;
  height: max(32px, var(--touch));
  border: none;
  outline: none;
  background: none;
  color: var(--ink);
  font-size: var(--fs-base);
}
.palette-field::placeholder {
  color: var(--ink-3);
}
/* The cross, not the button around it, ends where the text of the rows ends. */
.palette-close {
  margin-right: -7px;
}
.palette-body {
  flex: 1;
  min-height: 0;
  padding: 6px calc(var(--palette-inset) - var(--palette-reach)) 8px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  scroll-padding-block: 32px 8px;
}
.palette-heading {
  padding: 8px var(--palette-reach) 4px;
}
.palette-looking {
  padding-inline: var(--palette-reach);
}
.palette-note {
  margin: 0;
  padding: 8px var(--palette-reach) 0;
  color: var(--ink-3);
}
@media (max-width: 860px) {
  .palette {
    padding: 0;
  }
  .palette-panel {
    width: 100%;
    height: 100dvh;
    max-height: none;
    border: none;
    border-radius: 0;
    background: var(--bg);
  }
  .palette-panel,
  .palette-head {
    flex-direction: column-reverse;
  }
  .palette-head {
    display: flex;
    gap: 8px;
    padding-bottom: calc(8px + env(safe-area-inset-bottom, 0px));
    border-bottom: none;
  }
  /* The field and what closes it are two round pieces there, as over a page. */
  .palette-field,
  .palette-close {
    height: calc(var(--touch) + 4px);
    border-radius: var(--r-md);
    background: var(--bg-group);
  }
  .palette-field {
    padding: 0 18px;
  }
  .palette-close {
    width: calc(var(--touch) + 4px);
    margin: 0;
    color: var(--ink);
  }
  .above-keyboard > .palette-head {
    padding-bottom: 8px;
  }
  .palette-top {
    margin: 0;
  }
  .palette-body {
    padding-block: calc(6px + env(safe-area-inset-top, 0px)) 16px;
    mask-image: linear-gradient(black calc(100% - 16px), transparent);
  }
}
</style>
