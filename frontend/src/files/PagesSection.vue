<script setup lang="ts">
// The web pages of the workspace above its files, the one that changed last first.
import { computed, ref } from 'vue';
import { useChatWindowStore } from '../chat/chatWindow';
import { ago, dateTime } from '../lib/format';
import { basename } from '../lib/paths';
import { useNow } from '../lib/useNow';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useEditorTabsStore } from './editorTabs';
import { FOLDER, usePagesStore } from './pages';

const emit = defineEmits<{ chosen: [] }>();
const FEW = 5;
const pages = usePagesStore();
const tabs = useEditorTabsStore();
const workspace = useOpenWorkspaceStore();
const chat = useChatWindowStore();
const now = useNow();

const all = ref(false);
const rest = computed(() => pages.pages.length - FEW);
const place = computed(() => `${basename(workspace.folders[0] ?? '')}/${FOLDER}`);

function show(path: string) {
  tabs.openFile(workspace.folders[0]!, path);
  emit('chosen');
}
const write = () => chat.begin({ text: `Write a web page as one HTML file in the folder ${FOLDER}/. It should show ` });
</script>

<template>
  <section class="pages" aria-labelledby="files-pages">
    <h2 id="files-pages" :title="`Web pages in ${place}`">Pages</h2>
    <LoadState :of="pages.list" failed="The pages could not be loaded." :lines="2" :is-empty="() => !pages.pages.length">
      <template #empty><p class="pages__none">Slides, a report or a chart that an agent writes into {{ place }}.</p></template>
      <template #default>
        <button
          v-for="page in all ? pages.pages : pages.pages.slice(0, FEW)" :key="page.path" type="button" class="pages__row" :class="{ on: tabs.activeId === pages.pathOf(page) }"
          :title="`${place}/${page.path}`" @click="show(pages.pathOf(page))"
        >
          <AppIcon name="artifacts" :size="14" /><span class="pages__name">{{ page.path }}</span><time :title="dateTime(page.modified, now)">{{ ago(page.modified, now) }}</time>
        </button>
        <button v-if="rest > 0" type="button" class="btn quiet" @click="all = !all">{{ all ? 'Show fewer' : `Show ${rest} more` }}</button>
      </template>
    </LoadState>
    <button type="button" class="pages__row pages__row--new" @click="write"><AppIcon name="add" :size="14" /> New page</button>
  </section>
</template>

<style scoped>
.pages {
  flex: none;
  padding: 4px 6px 10px;
}
h2 {
  margin: 0;
  padding: 4px 8px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
}
.pages__none {
  margin: 0;
  padding: 0 8px 4px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: 1.5;
}
.pages__row {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 100%;
  height: 26px;
  padding: 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-2);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
  cursor: pointer;
}
.pages__row:hover {
  background: var(--bg-hover);
  color: var(--ink);
}
.pages__row.on {
  background: var(--bg-active);
  color: var(--ink);
}
.pages__row:focus-visible {
  outline: 2px solid var(--accent-ring);
  outline-offset: -2px;
}
.pages__row > svg {
  flex: none;
  color: var(--ink-3);
}
.pages__row--new {
  color: var(--ink-3);
}
.pages__name {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
time {
  flex: none;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
@media (pointer: coarse) {
  .pages__row {
    height: 36px;
  }
}
</style>
