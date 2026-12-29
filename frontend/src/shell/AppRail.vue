<script setup lang="ts">
// The rail: the workspace with its branches, the search and the pages, what runs, and the menu
// with Settings, Docs and the account. A phone has the bar at its foot instead.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { vMarker } from '../ui/motion';
import { hint } from '../ui/shortcuts';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { usePrefsStore } from '../stores/prefs';
import { useUiStore } from '../stores/ui';
import AccountMenu from './AccountMenu.vue';
import BrandHome from './BrandHome.vue';
import RailLink from './RailLink.vue';
import RunningList from './RunningList.vue';
import WorkspaceBranches from './WorkspaceBranches.vue';
import WorkspaceMenu from './WorkspaceMenu.vue';
import { SHELF_PAGES, WAY_PAGES, pageOf } from './nav';
import { usePageSigns } from './pageSigns';

defineProps<{ collapsed: boolean; /** None is open: the product stands in its place, and there are no pages. */ noWorkspace?: boolean }>();
const emit = defineEmits<{ toggle: [] }>();

const route = useRoute();
const workspace = useOpenWorkspaceStore();
const ui = useUiStore();
const prefs = usePrefsStore();

const page = computed(() => pageOf(route)?.id);
const signs = usePageSigns();
</script>

<template>
  <aside
    class="app-rail" :class="{ 'app-rail--fold': collapsed }" :data-theme="prefs.groundMode" aria-label="Navigation"
  >
    <div class="rail-head">
      <BrandHome v-if="noWorkspace" :folded="collapsed" />
      <WorkspaceMenu v-else :collapsed="collapsed" />
      <button
        type="button" class="icon-btn rail-fold-btn" :aria-expanded="!collapsed"
        :title="collapsed ? 'Expand navigation' : 'Collapse navigation'"
        :aria-label="collapsed ? 'Expand navigation' : 'Collapse navigation'" @click="emit('toggle')"
      ><AppIcon name="sidebar" /></button>
      <WorkspaceBranches v-if="workspace.id" :folded="collapsed" />
    </div>

    <nav v-if="!noWorkspace" v-marker class="rail-nav" aria-label="Pages">
      <div class="rail-group">
        <button
          type="button" class="nav-btn" :title="`Search and run commands (${hint('palette')})`"
          aria-label="Search and run commands" @click="ui.showPalette = true"
        >
          <span class="nav-ico"><AppIcon name="search" :size="18" /></span>
          <span class="nav-label">Search</span>
          <kbd class="nav-key">{{ hint('palette') }}</kbd>
        </button>
      </div>
      <div class="rail-group">
        <RailLink v-for="item in WAY_PAGES" :key="item.id" :item="item" :current="page === item.id" :folded="collapsed" :sign="signs[item.id]" />
      </div>
      <div class="rail-group">
        <RailLink v-for="item in SHELF_PAGES" :key="item.id" :item="item" :current="page === item.id" :folded="collapsed" />
      </div>
    </nav>

    <RunningList :folded="collapsed" />

    <div class="rail-foot">
      <AccountMenu :collapsed="collapsed" />
    </div>
  </aside>
</template>
