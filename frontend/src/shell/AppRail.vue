<script setup lang="ts">
// The rail: the workspace with its branches, the search, the pages, who is at
// work, and the account. Below the phone breakpoint it is a drawer.
import { computed, ref, watch } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import { ProductSwitcher } from 'latere-ui';
import AppIcon from '../ui/AppIcon.vue';
import BrandMark from '../ui/BrandMark.vue';
import { useLayer } from '../ui/layers';
import { hint, keysOf } from '../ui/shortcuts';
import { useChatStore } from '../chat/chats';
import { BOARD } from '../lib/links';
import type { ConnState } from '../lib/useSse';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import AccountControl from './AccountControl.vue';
import WorkspaceBranches from './WorkspaceBranches.vue';
import WorkspaceMenu from './WorkspaceMenu.vue';
import { NAV_GROUPS, pageOf } from './nav';
import { derivePresence } from './presence';
import { useNewTasks } from './useNewTasks';

const props = defineProps<{ collapsed: boolean; connState: ConnState }>();
const emit = defineEmits<{ toggle: [] }>();

const route = useRoute();
const config = useConfigStore();
const tasks = useTaskStore();
const auth = useAuthStore();
const ui = useUiStore();

const page = computed(() => pageOf(route.path)?.id);
const hasNewTasks = useNewTasks();
const boardCount = computed(() => {
  const { running, waiting, failed } = tasks.counts;
  return { total: running + waiting + failed, text: `${running} running, ${waiting} waiting, ${failed} failed` };
});
const chats = useChatStore();
const folded = computed(() => props.collapsed && !ui.railOpen);
const presence = computed(() => derivePresence({
  tasks: tasks.tasks,
  chat: chats.running ? { id: chats.running, name: chats.nameOf(chats.running) } : null,
  me: auth.me,
  harness: config.server?.default_sandbox || 'claude',
}).filter((p) => !folded.value || p.to));

const signInOffered = computed(() => config.server?.auth_enabled === true);
watch(signInOffered, (on) => { if (on && !auth.loaded) void auth.fetchMe(); }, { immediate: true });

const rail = ref<HTMLElement | null>(null);
const closeDrawer = () => { ui.railOpen = false; };
useLayer(rail, () => ui.railOpen, { modal: true, close: closeDrawer });
watch(() => route.fullPath, closeDrawer);
</script>

<template>
  <aside
    ref="rail" class="app-rail" :class="{ 'app-rail--fold': collapsed && !ui.railOpen, 'app-rail--open': ui.railOpen }"
    aria-label="Navigation" tabindex="-1"
  >
    <div class="rail-head">
      <RouterLink :to="BOARD" class="rail-brand" aria-label="Wallfacer, to the board">
        <BrandMark class="rail-mark" />
        <span class="rail-name wallfacer-brand">Wallfacer</span>
      </RouterLink>
      <ProductSwitcher v-if="!collapsed || ui.railOpen" current="wallfacer" size="sm" class="rail-products" />
      <button
        type="button" class="icon-btn sm rail-fold-btn" :aria-expanded="!collapsed"
        :title="collapsed ? 'Widen the navigation' : 'Narrow the navigation'"
        :aria-label="collapsed ? 'Widen the navigation' : 'Narrow the navigation'" @click="emit('toggle')"
      ><AppIcon name="sidebar" :size="14" /></button>
    </div>

    <div class="rail-workspace">
      <WorkspaceMenu :collapsed="collapsed && !ui.railOpen" :conn-state="connState" />
      <WorkspaceBranches v-if="!collapsed || ui.railOpen" />
    </div>

    <button
      type="button" class="rail-search" :title="`Search and run commands (${hint('palette')})`"
      aria-label="Search and run commands" @click="closeDrawer(); ui.showPalette = true"
    >
      <AppIcon name="search" :size="14" />
      <span class="rail-search-label">Search or command</span>
      <kbd class="key rail-search-hint">{{ keysOf('palette').join('') }}</kbd>
    </button>

    <nav class="rail-nav" aria-label="Pages">
      <div v-for="group in NAV_GROUPS" :key="group.label ?? 'bottom'" class="rail-group" :class="{ 'rail-group--bottom': group.pin === 'bottom' }">
        <div v-if="group.label" class="eyebrow rail-eyebrow">{{ group.label }}</div>
        <RouterLink
          v-for="item in group.items" :key="item.id" :to="item.to" class="nav-btn" :class="{ active: page === item.id }"
          :aria-current="page === item.id ? 'page' : undefined" :title="collapsed ? item.label : undefined" :data-nav="item.id"
        >
          <span class="nav-ico"><AppIcon :name="item.icon" /></span>
          <span class="nav-label">{{ item.label }}</span>
          <template v-if="item.id === 'board'">
            <span v-if="boardCount.total > 0" class="count nav-count" :title="boardCount.text" :aria-label="boardCount.text">{{ boardCount.total }}</span>
            <span v-else-if="hasNewTasks" class="nav-dot" title="New tasks" aria-label="New tasks" />
          </template>
        </RouterLink>
      </div>

      <div v-if="presence.length" class="rail-presence" role="group" aria-label="At work">
        <div class="eyebrow rail-eyebrow" aria-hidden="true">At work</div>
        <component
          :is="p.to ? RouterLink : 'div'" v-for="p in presence" :key="p.id" :to="p.to" class="rail-presence-item" :class="{ 'rail-presence-item--self': p.kind === 'self' }"
          :title="p.doing ? `${p.name}\n${p.doing}` : p.name" :aria-label="p.doing ? `${p.name}. ${p.doing}` : undefined"
          @click="p.kind === 'chat' && chats.choose(p.id)"
        >
          <span class="pill-dot" aria-hidden="true" />
          <span class="rail-presence-text">
            <span class="rail-presence-name">{{ p.name }}</span>
            <span v-if="p.doing" class="rail-presence-doing">{{ p.doing }}</span>
          </span>
        </component>
      </div>
    </nav>

    <div v-if="signInOffered" class="rail-foot">
      <AccountControl placement="bottom-start" />
    </div>
  </aside>
</template>
