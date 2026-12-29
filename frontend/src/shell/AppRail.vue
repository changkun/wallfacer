<script setup lang="ts">
// The rail: the workspace with its branches, the search and the pages, who is at
// work, and the menu with Settings, Docs and the account. Below the phone
// breakpoint it is a drawer.
import { computed, ref, watch } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import LogoMark from '../ui/LogoMark.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { vMarker } from '../ui/motion';
import { hint } from '../ui/shortcuts';
import { useChatStore } from '../chat/chats';
import { logoOf, modelName } from '../models/models';
import { useWaitingErrors } from '../production/waiting';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { usePrefsStore } from '../stores/prefs';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import AccountMenu from './AccountMenu.vue';
import RailLink from './RailLink.vue';
import WorkspaceBranches from './WorkspaceBranches.vue';
import WorkspaceMenu from './WorkspaceMenu.vue';
import { SHELF_PAGES, WAY_PAGES, pageOf } from './nav';
import { workIsListed } from '../task/now';
import { derivePresence, type PresenceEntry } from './presence';
import { useNewTasks } from './useNewTasks';

const props = defineProps<{ collapsed: boolean }>();
const emit = defineEmits<{ toggle: [] }>();

const route = useRoute();
const config = useConfigStore();
const tasks = useTaskStore();
const workspace = useOpenWorkspaceStore();
const auth = useAuthStore();
const ui = useUiStore();
const prefs = usePrefsStore();

const page = computed(() => pageOf(route)?.id);
const hasNewTasks = useNewTasks();
const errors = useWaitingErrors();
/** The drawer of a phone has the number of the bar at its foot, which leaves out what runs. */
const boardCount = computed(() => {
  const { running, waiting, failed } = tasks.counts;
  if (ui.railOpen) return { total: waiting + failed, text: `${waiting} waiting, ${failed} failed` };
  return { total: running + waiting + failed, text: `${running} running, ${waiting} waiting, ${failed} failed` };
});
const chats = useChatStore();
const folded = computed(() => props.collapsed && !ui.railOpen);
const presence = computed(() => derivePresence({
  tasks: workIsListed.value ? [] : tasks.tasks,
  chat: chats.running ? { id: chats.running, name: chats.nameOf(chats.running) } : null,
  me: auth.me,
  settings: config.server,
}).filter((p) => !folded.value || p.to));
const detail = (p: PresenceEntry) => [p.doing, p.model && modelName(config.server, p.model)].filter(Boolean).join(', ');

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
        <RailLink v-for="item in WAY_PAGES" :key="item.id" :item="item" :current="page === item.id" :folded="folded">
          <template v-if="item.id === 'board'">
            <span v-if="boardCount.total > 0" class="count nav-count" :title="boardCount.text" :aria-label="boardCount.text">{{ boardCount.total }}</span>
            <span v-else-if="hasNewTasks" class="nav-dot" title="New tasks" aria-label="New tasks" />
          </template>
          <span v-if="item.id === 'shipping' && errors.words" class="nav-dot nav-dot--err" :title="errors.words" :aria-label="errors.words" />
        </RailLink>
      </div>
      <div class="rail-group">
        <RailLink v-for="item in SHELF_PAGES" :key="item.id" :item="item" :current="page === item.id" :folded="folded" />
      </div>
    </nav>

    <div v-if="presence.length" class="rail-presence" role="group" aria-label="Running">
      <div class="eyebrow rail-eyebrow" aria-hidden="true">Running</div>
      <component
        :is="p.to ? RouterLink : 'div'" v-for="p in presence" :key="p.id" :to="p.to" class="rail-presence-item" :class="{ 'rail-presence-item--self': p.kind === 'self' }"
        :title="p.doing ? `${p.name}\n${detail(p)}` : p.name" :aria-label="p.doing ? `${p.name}. ${detail(p)}` : undefined"
        @click="p.kind === 'chat' && chats.choose(p.id)"
      >
        <StateGlyph class="rail-presence-glyph" :glyph="p.kind === 'self' ? 'ready' : 'run'" label="" :size="14" />
        <span class="rail-presence-text">
          <span class="rail-presence-name">{{ p.name }}</span>
          <span v-if="p.doing" class="rail-presence-doing">{{ p.doing }}</span>
        </span>
        <LogoMark v-if="p.model" class="rail-presence-logo" :name="logoOf(config.server, p.model)" plain :size="13" />
      </component>
    </div>

    <div class="rail-foot">
      <AccountMenu :collapsed="folded" />
    </div>
  </aside>
</template>
