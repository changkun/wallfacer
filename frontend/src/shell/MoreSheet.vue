<script setup lang="ts">
// What the bar at the foot of a phone has no room for, in a sheet that comes from there: the
// workspace with its branches, what runs, the other pages, the account, and the search and a new
// chat, which stand where the thumb is. The bar is away while a page shows one thing, and its pages are
// here then.
import { computed, watch } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import AppDialog from '../ui/AppDialog.vue';
import AppIcon from '../ui/AppIcon.vue';
import { oneThing } from '../ui/bar';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useUiStore } from '../stores/ui';
import AccountMenu from './AccountMenu.vue';
import BrandHome from './BrandHome.vue';
import { useNewChat } from './newChat';
import { PHONE_MENU, PHONE_PAGES, WORK_PAGES, entryAt } from './nav';
import { usePageGroups } from './pageGroups';
import { usePageSigns } from './pageSigns';
import PageTile from './PageTile.vue';
import RunningList from './RunningList.vue';
import WorkspaceBranches from './WorkspaceBranches.vue';
import WorkspaceMenu from './WorkspaceMenu.vue';

const route = useRoute();
const config = useConfigStore();
const workspace = useOpenWorkspaceStore();
const ui = useUiStore();
const signs = usePageSigns();

const { open: inGroup, entries } = usePageGroups();
// Without a workspace the others all lead to its first page.
const pages = computed(() => [
  ...(workspace.id ? [...(oneThing.value ? PHONE_PAGES : []), ...entries.value, ...WORK_PAGES.filter((p) => !PHONE_PAGES.includes(p))] : []),
  ...PHONE_MENU,
]);
/** Two rows of one length, once they are too many for one on a phone. */
const across = computed(() => (pages.value.length > 5 ? Math.ceil(pages.value.length / 2) : pages.value.length));
const page = computed(() => inGroup.value?.group.id ?? entryAt(pages.value, route)?.id);
const newer = computed(() => config.server?.newer?.version);

// The search opens the menu of workspaces, which is in the sheet.
const open = computed(() => ui.showMore || ui.showWorkspaces);
function close() {
  ui.showMore = false;
  ui.showWorkspaces = false;
}
watch([() => route.fullPath, () => workspace.id], close);

const newChat = useNewChat();
function begin() {
  close();
  void newChat();
}
function search() {
  close();
  ui.showPalette = true;
}
</script>

<template>
  <AppDialog :open="open" title="More" @close="close">
    <template #title>
      <div class="more__head">
        <WorkspaceMenu v-if="workspace.id" :collapsed="false" />
        <BrandHome v-else @click="close" />
      </div>
    </template>
    <div class="more">
      <WorkspaceBranches v-if="workspace.id" class="more__branches" />
      <RunningList />
      <nav class="more__pages" aria-label="Pages" :style="{ gridTemplateColumns: `repeat(${across}, minmax(0, 1fr))` }">
        <PageTile v-for="p in pages" :key="p.id" class="more__page" :icon="p.icon" :label="p.label" :to="p.to" :current="p.id === page" :sign="signs[p.id]" @click="close" />
      </nav>
      <RouterLink v-if="newer" to="/settings?tab=about" class="btn quiet block" :aria-current="undefined" @click="close">
        <AppIcon name="download" :size="14" /> Update <span class="more__version">{{ newer }}</span>
      </RouterLink>
      <AccountMenu v-if="config.server?.auth_enabled" account :collapsed="false" />
      <div v-if="workspace.id" class="more__foot">
        <div class="field-wrap">
          <AppIcon name="search" :size="14" />
          <button type="button" class="field reach more__search" @click="search">Search</button>
        </div>
        <button type="button" class="btn" @click="begin"><AppIcon name="compose" :size="14" /> New chat</button>
      </div>
    </div>
  </AppDialog>
</template>

<style scoped>
.more {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
/* The arrow stands behind the name, and not beside the cross that closes the sheet. */
.more__head > :deep(button) {
  width: auto;
  max-width: 100%;
  line-height: 1.4;
}
/* Its words begin where the text of the sheet does. */
.more__head {
  margin: -10px 0 -10px calc(-1 * var(--row-reach));
}
.more__branches {
  margin-top: -6px; /* the button is higher than the words, and the sheet cuts what stands above it */
}
.more__branches,
.more > .running {
  margin-inline: calc(-1 * var(--row-reach));
}
.more__pages {
  display: grid;
  gap: 4px;
}
.more__page {
  min-height: 56px;
  color: var(--ink-2);
}
.more__version {
  margin-left: auto;
  color: var(--ink-3);
}
.more__foot {
  display: flex;
  align-items: center;
  gap: 8px;
}
.more__foot > .field-wrap {
  flex: 1;
}
.more__search {
  min-height: var(--h-button); /* as high as the button beside it */
  color: var(--ink-3);
  text-align: left;
}
</style>
