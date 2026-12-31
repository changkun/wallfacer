<script setup lang="ts">
// The artifacts of the workspace as small pictures of themselves, the one that changed last first.
import { RouterLink } from 'vue-router';
import { ago, dateTime } from '../lib/format';
import { artifactLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useEditorTabsStore } from './editorTabs';
import { isWebPage, usePagesStore } from './pages';

const pages = usePagesStore();
const tabs = useEditorTabsStore();
const now = useNow();
</script>

<template>
  <ul class="artifact-cards">
    <li v-for="page in pages.pages" :key="pages.pathOf(page)" class="artifact-card">
      <!-- Only to look at: a press anywhere opens the artifact itself. Each runs a page, so one that is out of sight waits. -->
      <span class="artifact-card__picture" aria-hidden="true" inert>
        <iframe v-if="isWebPage(page.path)" :key="page.modified" :src="page.url" title="" tabindex="-1" loading="lazy" sandbox="allow-scripts" />
        <img v-else :key="page.modified" :src="page.url" alt="" loading="lazy">
      </span>
      <RouterLink class="artifact-card__name" :to="artifactLink(pages.pathOf(page))" :title="pages.nameOf(page)">{{ pages.nameOf(page) }}</RouterLink>
      <span v-if="tabs.isDirty(pages.pathOf(page))" class="artifact-card__facts artifact-card__facts--edited">Not saved</span>
      <span v-else class="artifact-card__facts" :title="dateTime(page.modified, now)">{{ ago(page.modified, now) }}</span>
    </li>
  </ul>
</template>

<style scoped>
.artifact-cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: 20px 16px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.artifact-card {
  position: relative;
  min-width: 0;
}
.artifact-card__picture {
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
.artifact-card:hover > .artifact-card__picture {
  border-color: var(--ink-4);
}
/* As in a window five times as wide, so that the whole of its beginning is in the picture. */
.artifact-card__picture > iframe {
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
.artifact-card__picture > img {
  width: 100%;
  height: 100%;
  object-fit: contain;
}
.artifact-card__name {
  display: block;
  overflow: hidden;
  color: var(--ink);
  font-size: var(--fs-base);
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.artifact-card__name::after {
  content: "";
  position: absolute;
  inset: 0;
  border-radius: var(--r-lg);
}
.artifact-card__name:focus-visible {
  outline: none;
}
.artifact-card__name:focus-visible::after {
  outline: 2px solid var(--focus-ring);
  outline-offset: 2px;
}
.artifact-card__facts {
  display: block;
  overflow: hidden;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.artifact-card__facts--edited {
  color: var(--warn-ink);
}
</style>
