<script setup lang="ts">
// The rail: the workspace with its branches, a new chat and the search, what is about the workspace,
// its projects, the work of all of them, the chats of no project, what runs, and who is signed in, beside the settings.
// A phone has the bar at its foot instead.
import { computed, ref } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import ChatRows from '../chat/ChatRows.vue';
import { useChatRows } from '../chat/chatRows';
import { useChatStore } from '../chat/chats';
import AddProject from '../projects/AddProject.vue';
import ProjectList from '../projects/ProjectList.vue';
import { useProjectsStore } from '../projects/projects';
import AppIcon from '../ui/AppIcon.vue';
import { useSlide, vMarker } from '../ui/motion';
import { hint } from '../ui/shortcuts';
import { useVisited } from '../ui/visited';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { usePrefsStore } from '../stores/prefs';
import { useUiStore } from '../stores/ui';
import AccountMenu from './AccountMenu.vue';
import BrandHome from './BrandHome.vue';
import RailLink from './RailLink.vue';
import RunningList from './RunningList.vue';
import WorkspaceBranches from './WorkspaceBranches.vue';
import WorkspaceMenu from './WorkspaceMenu.vue';
import { useHeldScroll } from './heldScroll';
import { useNewChat } from './newChat';
import { FIRST_PAGES, SETTINGS_PAGE, WORK_PAGES, pageOf } from './nav';
import { usePageGroups } from './pageGroups';
import { usePageSigns } from './pageSigns';

const props = defineProps<{ collapsed: boolean; /** None is open: the product stands in its place, and there are no pages. */ noWorkspace?: boolean }>();
const emit = defineEmits<{ toggle: [] }>();

const route = useRoute();
const workspace = useOpenWorkspaceStore();
const ui = useUiStore();
const prefs = usePrefsStore();

const page = computed(() => pageOf(route)?.id);
const signs = usePageSigns();
const { open: inGroup, entries } = usePageGroups();
const projects = useProjectsStore();
const newChat = useNewChat();
const visited = useVisited();
const chats = useChatStore();
// Folded, they would all have the same mark.
const loose = useChatRows();
const hasChats = computed(() => !props.collapsed && loose.rows.value.length > 0);

// The head has the branches or what there is to do with them, which can be of another height.
const pages = ref<HTMLElement | null>(null);
useSlide(pages, () => props.collapsed);
const room = useHeldScroll(pages, () => props.collapsed);
</script>

<template>
  <aside
    class="app-rail" :class="{ 'app-rail--fold': collapsed }" :data-theme="prefs.groundMode" aria-label="Navigation"
  >
    <div class="rail-head">
      <BrandHome v-if="noWorkspace" :folded="collapsed" />
      <WorkspaceMenu v-else :collapsed="collapsed" />
      <span v-if="!collapsed" class="rail-ways">
        <button type="button" class="icon-btn" aria-label="Back" title="Back" :disabled="!visited.before.value" @click="visited.back"><AppIcon name="back" /></button>
        <button type="button" class="icon-btn" aria-label="Forward" title="Forward" :disabled="!visited.after.value" @click="visited.forward"><AppIcon name="forward" /></button>
      </span>
      <button
        type="button" class="icon-btn rail-fold-btn" :aria-expanded="!collapsed"
        :title="collapsed ? t('Expand navigation') : t('Collapse navigation')"
        :aria-label="collapsed ? t('Expand navigation') : t('Collapse navigation')" @click="emit('toggle')"
      ><AppIcon name="sidebar" /></button>
      <WorkspaceBranches v-if="workspace.id" :folded="collapsed" />
    </div>

    <nav v-if="!noWorkspace" ref="pages" v-marker="[route.fullPath, chats.open]" class="rail-nav" aria-label="Pages" :style="room ? { paddingBottom: `${room}px` } : undefined">
      <div class="rail-group">
        <button type="button" class="nav-btn" :class="{ active: loose.begins.value }" :aria-current="loose.begins.value ? 'page' : undefined" :title="t('New chat ({0})', hint('newChat'))" aria-label="New chat" @click="newChat()">
          <span class="nav-ico"><AppIcon name="compose" :size="18" /></span>
          <span class="nav-label">New chat</span>
          <kbd class="nav-key">{{ hint('newChat') }}</kbd>
        </button>
        <button
          type="button" class="nav-btn" :title="t('Search and run commands ({0})', hint('palette'))"
          aria-label="Search and run commands" @click="ui.showPalette = true"
        >
          <span class="nav-ico"><AppIcon name="search" :size="18" /></span>
          <span class="nav-label">Search</span>
          <kbd class="nav-key">{{ hint('palette') }}</kbd>
        </button>
      </div>
      <div class="rail-group">
        <RailLink v-for="item in FIRST_PAGES" :key="item.id" :item="item" :current="page === item.id" :folded="collapsed" :sign="signs[item.id]" />
        <RailLink v-for="item in entries" :key="item.id" :item="item" :current="inGroup?.group.id === item.id" :folded="collapsed" />
      </div>
      <section class="rail-group" aria-labelledby="rail-projects">
        <header class="rail-title">
          <h2 id="rail-projects" class="eyebrow">Projects</h2>
          <AddProject button-class="icon-btn sm" :size="16" />
        </header>
        <ProjectList :folded="collapsed" />
      </section>
      <div class="rail-group">
        <header v-if="projects.several" class="rail-title"><h2 class="eyebrow">All projects</h2></header>
        <RailLink v-for="item in WORK_PAGES" :key="item.id" :item="item" :current="page === item.id" :folded="collapsed" :sign="signs[item.id]" />
      </div>
      <section v-if="hasChats" class="rail-group" aria-labelledby="rail-chats">
        <header class="rail-title"><h2 id="rail-chats" class="eyebrow">Chats</h2></header>
        <ChatRows :rows="loose.rows.value" :more="loose.more.value" :listed="loose.listed.value" />
      </section>
    </nav>

    <RunningList :folded="collapsed" />

    <div class="rail-foot">
      <AccountMenu :collapsed="collapsed" />
      <!-- Folded it would push up what is above it, and is in the menu. -->
      <RouterLink
        v-if="!collapsed" :to="SETTINGS_PAGE.to" class="icon-btn rail-settings" :aria-label="SETTINGS_PAGE.label" :title="t('{0} ({1})', { as: 'shortcut' }, SETTINGS_PAGE.label, hint('settings'))"
        :data-nav="SETTINGS_PAGE.id" :aria-current="page === SETTINGS_PAGE.id ? 'page' : undefined"
      ><AppIcon :name="SETTINGS_PAGE.icon" /></RouterLink>
    </div>
  </aside>
</template>
