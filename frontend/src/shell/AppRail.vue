<script setup lang="ts">
// The rail: the workspace with its branches, the search and the pages, who is at
// work, and the menu with Settings, Docs and the account. Below the phone
// breakpoint it is a drawer.
import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import { vMarker } from '../ui/motion';
import { hint } from '../ui/shortcuts';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { usePrefsStore } from '../stores/prefs';
import { useUiStore } from '../stores/ui';
import AccountMenu from './AccountMenu.vue';
import RailLink from './RailLink.vue';
import RunningList from './RunningList.vue';
import WorkspaceBranches from './WorkspaceBranches.vue';
import WorkspaceMenu from './WorkspaceMenu.vue';
import { SHELF_PAGES, WAY_PAGES, pageOf } from './nav';
import { usePageSigns } from './pageSigns';

const props = defineProps<{ collapsed: boolean }>();
const emit = defineEmits<{ toggle: [] }>();

const route = useRoute();
const workspace = useOpenWorkspaceStore();
const ui = useUiStore();
const prefs = usePrefsStore();

const page = computed(() => pageOf(route)?.id);
const signs = usePageSigns();
const folded = computed(() => props.collapsed && !ui.railOpen);

const rail = ref<HTMLElement | null>(null);
const closeDrawer = () => { ui.railOpen = false; };
useLayer(rail, () => ui.railOpen, { modal: true, close: closeDrawer });
watch(() => route.fullPath, closeDrawer);
</script>

<template>
  <aside
    ref="rail" class="app-rail" :class="{ 'app-rail--fold': collapsed && !ui.railOpen, 'app-rail--open': ui.railOpen }"
    :data-theme="prefs.groundMode" aria-label="Navigation" tabindex="-1"
  >
    <div class="rail-head">
      <WorkspaceMenu :collapsed="folded" />
      <button
        type="button" class="icon-btn rail-fold-btn" :aria-expanded="!collapsed"
        :title="collapsed ? 'Expand navigation' : 'Collapse navigation'"
        :aria-label="collapsed ? 'Expand navigation' : 'Collapse navigation'" @click="emit('toggle')"
      ><AppIcon name="sidebar" :size="14" /></button>
      <WorkspaceBranches v-if="workspace.id" :folded="folded" />
    </div>

    <nav v-marker class="rail-nav" aria-label="Pages">
      <div class="rail-group">
        <button
          type="button" class="nav-btn" :title="`Search and run commands (${hint('palette')})`"
          aria-label="Search and run commands" @click="closeDrawer(); ui.showPalette = true"
        >
          <span class="nav-ico"><AppIcon name="search" /></span>
          <span class="nav-label">Search</span>
          <kbd class="nav-key">{{ hint('palette') }}</kbd>
        </button>
      </div>
      <div class="rail-group">
        <RailLink v-for="item in WAY_PAGES" :key="item.id" :item="item" :current="page === item.id" :folded="folded" :sign="signs[item.id]" />
      </div>
      <div class="rail-group">
        <RailLink v-for="item in SHELF_PAGES" :key="item.id" :item="item" :current="page === item.id" :folded="folded" />
      </div>
    </nav>

    <RunningList :folded="folded" />

    <div class="rail-foot">
      <AccountMenu :collapsed="folded" />
    </div>
  </aside>
</template>
