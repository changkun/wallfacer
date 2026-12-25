<script setup lang="ts">
// The board and the open files as tabs, above what they show. With the board
// alone there is nothing to choose, and the strip is not there.
import { nextTick, ref, watch } from 'vue';
import { plural } from '../lib/format';
import { basename, parentOf } from '../lib/paths';
import { useTaskStore } from '../stores/tasks';
import AppIcon from '../ui/AppIcon.vue';
import { useShortcuts } from '../ui/shortcuts';
import { BOARD_TAB_ID, useEditorTabsStore } from './editorTabs';
import { fileIcon } from './fileIcon';
import { useFolderChanges } from './folderChanges';

const tabs = useEditorTabsStore();
const tasks = useTaskStore();

// On the board too, where the browser would offer to save the page.
useShortcuts({ save: () => { void tabs.save(tabs.activeId); } });
useFolderChanges(() => tabs.tabs.map((t) => parentOf(t.path)), tabs.lookAgain);

const strip = ref<HTMLElement | null>(null);
const active = () => strip.value?.querySelector<HTMLElement>('[aria-selected="true"]');
watch(() => [tabs.activeId, tabs.tabs.length], async () => {
  await nextTick();
  active()?.parentElement!.scrollIntoView({ inline: 'nearest', block: 'nearest' });
}, { immediate: true });

async function onKey(e: KeyboardEvent, id: string) {
  const ids = [BOARD_TAB_ID, ...tabs.tabs.map((t) => t.path)];
  const at = ids.indexOf(id);
  const to = { ArrowRight: ids[at + 1] ?? ids[0], ArrowLeft: ids.at(at - 1)!, Home: ids[0], End: ids.at(-1)! }[e.key];
  if (to !== undefined) tabs.activeId = to;
  else if (e.key === 'Delete') await tabs.close(id);
  else return;
  e.preventDefault();
  await nextTick();
  active()?.focus();
}
</script>

<template>
  <div v-if="tabs.tabs.length" ref="strip" class="editor-tabs" role="tablist" aria-label="The board and the open files">
    <div class="editor-tab" :class="{ on: tabs.activeId === BOARD_TAB_ID }" role="presentation">
      <button
        type="button" class="editor-tab__name" role="tab" :aria-selected="tabs.activeId === BOARD_TAB_ID"
        :tabindex="tabs.activeId === BOARD_TAB_ID ? 0 : -1" @click="tabs.activeId = BOARD_TAB_ID" @keydown="onKey($event, BOARD_TAB_ID)"
      >
        <AppIcon name="board" :size="14" /> Board
        <span v-if="tasks.counts.running" class="editor-tab__running" :title="`${plural(tasks.counts.running, 'task')} in progress`">
          <AppIcon name="spinner" :size="12" /><span class="editor-tab__said">{{ plural(tasks.counts.running, 'task') }} in progress</span>
        </span>
        <span v-if="tasks.counts.waiting" class="editor-tab__dot" :title="`${plural(tasks.counts.waiting, 'task')} waiting for you`">
          <span class="editor-tab__said">{{ plural(tasks.counts.waiting, 'task') }} waiting for you</span>
        </span>
      </button>
    </div>
    <div
      v-for="tab in tabs.tabs" :key="tab.path" class="editor-tab" :class="{ on: tabs.activeId === tab.path, edited: tabs.isDirty(tab.path) }"
      role="presentation" @auxclick="$event.button === 1 && tabs.close(tab.path)"
    >
      <button
        type="button" class="editor-tab__name" role="tab" :aria-selected="tabs.activeId === tab.path" :title="tab.path"
        :tabindex="tabs.activeId === tab.path ? 0 : -1"
        @click="tabs.activeId = tab.path" @dblclick="tab.preview = false" @keydown="onKey($event, tab.path)"
      >
        <AppIcon :name="fileIcon(basename(tab.path))" :size="14" />
        <span class="editor-tab__label" :class="{ 'editor-tab__label--preview': tab.preview }">{{ tabs.labelFor(tab) }}</span>
        <span v-if="tabs.isDirty(tab.path)" class="editor-tab__said">, not saved</span>
      </button>
      <button
        type="button" class="editor-tab__close" tabindex="-1" :aria-label="`Close ${tabs.labelFor(tab)}`"
        :title="tabs.isDirty(tab.path) ? 'Close (not saved)' : 'Close'" @click="tabs.close(tab.path)"
      ><span class="editor-tab__dot" /><AppIcon name="close" :size="12" /></button>
    </div>
  </div>
</template>

<style scoped>
.editor-tabs {
  flex: none;
  display: flex;
  align-items: center;
  gap: 2px;
  box-sizing: border-box;
  height: 36px;
  padding: 0 8px;
  overflow-x: auto;
  overflow-y: hidden;
  background: var(--bg-sunk);
  border-bottom: 1px solid var(--rule);
  scrollbar-width: none;
}
.editor-tabs::-webkit-scrollbar {
  display: none;
}
.editor-tab {
  flex: none;
  display: flex;
  align-items: center;
  max-width: 220px;
  height: 26px;
  padding-right: 4px;
  border-radius: var(--r-sm);
  color: var(--ink-3);
  transition: color var(--dur-hover), background var(--dur-hover);
}
.editor-tab:hover,
.editor-tab.on {
  color: var(--ink);
}
.editor-tab:hover {
  background: var(--bg-hover);
}
.editor-tab.on {
  background: var(--bg-active);
}
.editor-tab__name {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  height: 100%;
  padding: 0 6px 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: inherit;
  font: inherit;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  white-space: nowrap;
  cursor: pointer;
}
.editor-tab__name:focus-visible {
  outline: 2px solid var(--accent-ring);
  outline-offset: -4px;
}
.editor-tab__label {
  overflow: hidden;
  text-overflow: ellipsis;
}
.editor-tab__label--preview {
  font-style: italic;
}
.editor-tab__running {
  display: flex;
  color: var(--run);
}
.editor-tab__dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--warn);
}
/* For a screen reader; the tooltip says the same. */
.editor-tab__said {
  position: absolute;
  overflow: hidden;
  width: 1px;
  height: 1px;
  clip-path: inset(50%);
}
.editor-tab__close {
  flex: none;
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  padding: 0;
  border: none;
  border-radius: var(--r-xs);
  background: none;
  color: var(--ink-3);
  cursor: pointer;
}
.editor-tab__close:hover {
  background: var(--bg-active);
  color: var(--ink);
}
/* The cross comes with the pointer; until then an edited file shows its dot. */
.editor-tab__close > .editor-tab__dot,
.editor-tab:not(.on, :hover) .editor-tab__close > svg,
.editor-tab.edited:not(:hover) .editor-tab__close > svg {
  display: none;
}
.editor-tab.edited:not(:hover) .editor-tab__close > .editor-tab__dot {
  display: block;
}
</style>
