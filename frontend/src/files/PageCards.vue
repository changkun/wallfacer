<script setup lang="ts">
// The pages of the workspace as small pictures of themselves, the one that changed last first.
import { computed, ref } from 'vue';
import type { PageFile } from '../api/types';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import { useEditorTabsStore } from './editorTabs';
import { usePagesStore } from './pages';

const pages = usePagesStore();
const tabs = useEditorTabsStore();
const now = useNow();

/** Each of them runs a page, so there are few until the person wants all. */
const FEW = 4;
const all = ref(false);
const shown = computed(() => (all.value ? pages.pages : pages.pages.slice(0, FEW)));
const facts = (page: PageFile) => [pages.repositoryOf(page), ago(page.modified, now.value)].filter(Boolean).join(' · ');
</script>

<template>
  <section class="page-cards" aria-labelledby="files-pages">
    <h2 id="files-pages">Pages</h2>
    <ul>
      <li v-for="page in shown" :key="pages.pathOf(page)" class="page-card">
        <!-- Only to look at: a press anywhere opens the page itself. -->
        <span class="page-card__picture" aria-hidden="true" inert>
          <iframe v-if="pages.isWebPage(page)" :key="page.modified" :src="page.url" title="" tabindex="-1" loading="lazy" sandbox="allow-scripts" />
          <img v-else :key="page.modified" :src="page.url" alt="" loading="lazy">
        </span>
        <button type="button" class="page-card__name" :title="pages.nameOf(page)" @click="tabs.openFile(page.folder, pages.pathOf(page))">{{ pages.nameOf(page) }}</button>
        <span class="page-card__facts" :title="dateTime(page.modified, now)">{{ facts(page) }}</span>
      </li>
    </ul>
    <button v-if="pages.pages.length > FEW" type="button" class="btn quiet" @click="all = !all">{{ all ? 'Less' : 'More' }}</button>
  </section>
</template>

<style scoped>
ul {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: 16px 14px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.page-card {
  position: relative;
  min-width: 0;
}
.page-card__picture {
  display: block;
  position: relative;
  aspect-ratio: 8 / 5;
  overflow: hidden;
  margin-bottom: 6px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
  transition: border-color var(--dur-hover);
}
.page-card:hover > .page-card__picture {
  border-color: var(--ink-4);
}
/* As in a window five times as wide, so that the whole of its beginning is in the picture. */
.page-card__picture > iframe {
  position: absolute;
  inset: 0 auto auto 0;
  width: 500%;
  height: 500%;
  border: none;
  transform: scale(0.2);
  transform-origin: 0 0;
  /* A page without colors of its own is black on white, as in a browser. */
  color-scheme: light;
  background: Canvas;
}
.page-card__picture > img {
  width: 100%;
  height: 100%;
  object-fit: contain;
}
.page-card__name {
  display: block;
  width: 100%;
  overflow: hidden;
  padding: 0;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
}
.page-card__name::after {
  content: "";
  position: absolute;
  inset: 0;
  border-radius: var(--r-lg);
}
.page-card__name:focus-visible {
  outline: none;
}
.page-card__name:focus-visible::after {
  outline: 2px solid var(--focus-ring);
  outline-offset: 2px;
}
.page-card__facts {
  display: block;
  overflow: hidden;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.btn {
  margin: 8px 0 0 -9px;
}
</style>
