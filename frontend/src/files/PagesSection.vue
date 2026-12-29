<script setup lang="ts">
// The pages of the workspace above its files, the one that changed last first.
import { computed, ref } from 'vue';
import type { PageFile } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useEditorTabsStore } from './editorTabs';
import { usePagesStore } from './pages';

const emit = defineEmits<{ chosen: [] }>();
const FEW = 5;
const pages = usePagesStore();
const tabs = useEditorTabsStore();
const chat = useChatWindowStore();
const now = useNow();

const all = ref(false);
const rest = computed(() => pages.pages.length - FEW);

function show(page: PageFile) {
  tabs.openFile(page.folder, pages.pathOf(page));
  emit('chosen');
}
const begin = () => chat.begin({ text: 'Make a web page that shows ' });
</script>

<template>
  <section class="pages" aria-labelledby="files-pages">
    <h2 id="files-pages">Pages</h2>
    <button type="button" class="pages__row pages__row--new" @click="begin"><AppIcon name="add" :size="14" /> New page</button>
    <LoadState :of="pages.list" failed="The pages could not be loaded." :lines="0">
      <button
        v-for="page in all ? pages.pages : pages.pages.slice(0, FEW)" :key="pages.pathOf(page)" type="button" class="pages__row" :class="{ on: tabs.activeId === pages.pathOf(page) }"
        :title="pages.nameOf(page)" @click="show(page)"
      >
        <AppIcon name="artifacts" :size="14" /><span class="pages__name">{{ pages.nameOf(page) }}</span>
        <span v-if="pages.repositoryOf(page)" class="pages__in">{{ pages.repositoryOf(page) }}</span>
        <time :title="dateTime(page.modified, now)">{{ ago(page.modified, now) }}</time>
      </button>
      <button v-if="rest > 0" type="button" class="btn quiet" @click="all = !all">{{ all ? 'Show fewer' : `Show ${rest} more` }}</button>
    </LoadState>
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
.pages__row {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 100%;
  height: max(26px, var(--touch));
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
  outline: 2px solid var(--focus-ring);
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
.pages__in {
  flex: 0 1 auto;
  max-width: 40%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pages__in,
time {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
time {
  flex: none;
}
@media (pointer: coarse) {
  .pages__row {
    height: max(36px, var(--touch));
  }
}
</style>
