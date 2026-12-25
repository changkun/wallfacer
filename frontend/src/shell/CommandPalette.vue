<script setup lang="ts">
// The search over the whole console. The field keeps the focus while the
// arrows move through the rows; Tab goes on to what else can be done with the
// row that is selected.
import { computed, nextTick, ref, watch } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import { isComposing } from '../ui/composing';
import { useSpecStore } from '../stores/specs';
import { useUiStore } from '../stores/ui';
import { usePaletteRows, type PaletteRow } from './usePaletteRows';

const ui = useUiStore();
const specs = useSpecStore();

const query = ref('');
const selected = ref('');
const panel = ref<HTMLElement | null>(null);
const field = ref<HTMLInputElement | null>(null);
const list = ref<HTMLElement | null>(null);

const close = () => { ui.showPalette = false; };
useLayer(panel, () => ui.showPalette, { modal: true, close, initialFocus: () => field.value });
const { groups, failed } = usePaletteRows(query, () => ui.showPalette);

const rows = computed(() => groups.value.flatMap((g) => g.rows));
const row = computed(() => rows.value.find((r) => r.id === selected.value) ?? rows.value[0]);
watch(query, () => { selected.value = ''; });
watch(() => ui.showPalette, (open) => {
  if (!open) return;
  query.value = ui.paletteSeed;
  ui.paletteSeed = '';
  selected.value = '';
  if (!specs.tree.length) void specs.fetchTree();
}, { immediate: true });

function run(what: { run: () => unknown } | undefined) {
  if (!what) return;
  close();
  void what.run();
}

async function move(step: number) {
  if (!row.value) return;
  const at = rows.value.indexOf(row.value);
  selected.value = rows.value[(at + step + rows.value.length) % rows.value.length].id;
  await nextTick();
  list.value?.querySelector('[aria-selected="true"]')?.scrollIntoView?.({ block: 'nearest' });
}
function onEnter(e: KeyboardEvent) {
  if (!isComposing(e)) run(row.value);
}
const domId = (r: PaletteRow | undefined) => (r ? `palette-${r.id}` : undefined);
</script>

<template>
  <Teleport to="body">
    <div v-if="ui.showPalette" class="modal-overlay palette" @mousedown.self="close">
      <div ref="panel" class="pop palette-panel" role="dialog" aria-modal="true" aria-label="Search and run commands" tabindex="-1">
        <div class="palette-head">
          <AppIcon name="search" />
          <input
            ref="field" v-model="query" type="text" role="combobox" aria-expanded="true" aria-controls="palette-rows"
            :aria-activedescendant="domId(row)" aria-label="Search and run commands" placeholder="Search tasks, commands, specs and docs"
            autocomplete="off" spellcheck="false"
            @keydown.down.prevent="move(1)" @keydown.up.prevent="move(-1)" @keydown.enter.prevent="onEnter"
          >
        </div>
        <div id="palette-rows" ref="list" class="palette-rows" role="listbox" aria-label="Results">
          <div v-for="g in groups" :key="g.title" role="group" :aria-label="g.title">
            <div class="eyebrow palette-group">{{ g.title }}</div>
            <div
              v-for="r in g.rows" :id="domId(r)" :key="r.id" class="palette-row" role="option" :aria-selected="r === row"
              @click="run(r)" @mousemove="selected = r.id"
            >
              <AppIcon v-if="r.icon" :name="r.icon" :size="14" />
              <span class="palette-text">
                <span class="palette-title">{{ r.title }}</span>
                <!-- eslint-disable-next-line vue/no-v-html -- the server escapes the text and adds only <mark> -->
                <span v-if="r.snippetHtml" class="palette-snippet" v-html="r.snippetHtml" />
                <span v-else-if="r.snippet && query.trim()" class="palette-snippet">{{ r.snippet }}</span>
              </span>
              <span v-if="r.pill" class="pill" :class="r.pill.class">{{ r.pill.label }}</span>
              <span v-if="r.meta" class="palette-meta">{{ r.meta }}</span>
            </div>
          </div>
          <p v-if="!rows.length" class="palette-none">Nothing found</p>
          <p v-if="failed" class="palette-none" role="alert">The server did not answer: archived tasks and the text of the docs were not searched.</p>
        </div>
        <div class="palette-foot">
          <button v-for="m in row?.more" :key="m.id" type="button" class="btn sm ghost" :title="m.title" @click="run(m)">{{ m.label }}</button>
          <span class="palette-keys" aria-hidden="true"><kbd class="key">↑</kbd><kbd class="key">↓</kbd> move <kbd class="key">↩</kbd> open</span>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.palette {
  position: fixed;
  inset: 0;
  z-index: var(--z-layer);
  display: flex;
  align-items: flex-start;
  justify-content: center;
  padding: 10vh 16px 16px;
}
.palette-panel {
  width: min(680px, 100%);
  max-height: min(72vh, 720px);
}
.palette-head {
  display: flex;
  align-items: center;
  gap: 10px;
  flex: none;
  padding: 6px 16px;
  border-bottom: 1px solid var(--rule);
}
.palette-head > svg {
  color: var(--ink-3);
}
.palette-head input {
  flex: 1;
  min-width: 0;
  height: 40px;
  border: none;
  outline: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-md);
}
.palette-rows {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  padding: 6px;
}
.palette-group {
  padding: 8px 10px 4px;
}
.palette-row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 32px;
  padding: 5px 10px;
  border-radius: var(--r-sm);
  cursor: pointer;
}
.palette-row[aria-selected='true'] {
  background: var(--bg-sunk);
}
.palette-row > svg {
  color: var(--ink-3);
}
.palette-text {
  flex: 1;
  min-width: 0;
}
.palette-title,
.palette-snippet {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.palette-snippet {
  font-size: 12px;
  color: var(--ink-3);
}
.palette-snippet :deep(mark) {
  border-radius: var(--r-xs);
  background: var(--tint-amber);
  color: var(--ink);
}
.palette-meta {
  flex: none;
  max-width: 40%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font: 500 var(--fs-10) / 1.4 var(--font-mono);
  color: var(--ink-3);
}
.palette-none {
  margin: 0;
  padding: 10px;
  color: var(--ink-3);
}
.palette-foot {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
  min-height: 42px;
  padding: 6px 12px;
  border-top: 1px solid var(--rule);
}
.palette-keys {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-left: auto;
  font-size: var(--fs-10);
  color: var(--ink-3);
}
@media (max-width: 860px) {
  .palette {
    padding: 12px 8px;
  }
  .palette-meta,
  .palette-keys {
    display: none;
  }
  .palette-foot {
    flex-wrap: wrap;
  }
}
</style>
