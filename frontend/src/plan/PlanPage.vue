<script setup lang="ts">
// The plan: the list of specs, and beside it the spec, the roadmap or the
// prompt that the address names. On a narrow screen it is one or the other.
import { computed, onMounted, toRef, watch } from 'vue';
import { RouterLink } from 'vue-router';
import { usePageChat } from '../chat/chatWindow';
import { watchThemeReinit } from '../lib/mermaidRender';
import { PLAN } from '../lib/links';
import { useSse } from '../lib/useSse';
import type { SpecTree } from '../api/types';
import { useFileComments } from '../comments/fileComments';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useOrganizationsNow } from '../stores/organizations';
import { useSpecStore } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import CommentNotices from './CommentNotices.vue';
import PlanStart from './PlanStart.vue';
import PromptPage from './PromptPage.vue';
import RoadmapPage from './RoadmapPage.vue';
import SpecList from './SpecList.vue';
import SpecPage from './SpecPage.vue';
import { MAX, MIN, usePaneWidth } from './usePaneWidth';
import { usePlanAddress } from './usePlanAddress';

const auth = useAuthStore();
const config = useConfigStore();
const workspace = useOpenWorkspaceStore();
const specs = useSpecStore();

usePlanAddress();
const { width, folded, fold, resize, drag } = usePaneWidth();

useFileComments();
useOrganizationsNow();
useSse({ url: () => inWorkspace('/specs/stream'), listeners: { snapshot: (data) => specs.applyTree(data as SpecTree) } });
onMounted(() => {
  watchThemeReinit();
  if (!config.server) void config.load();
  if (!auth.loaded) void auth.fetchMe();
  void specs.fetchTree();
});
watch(() => workspace.foldersKey, (_now, before) => {
  if (before) void specs.fetchTree();
});

const list = {
  data: computed({ get: () => (specs.loaded ? specs.folders : undefined), set: () => {} }),
  error: toRef(specs, 'error'),
  loading: toRef(specs, 'loading'),
  reload: specs.fetchTree,
};
// Only the server can say that there are no specs; a failed load is no reason
// to start from nothing.
const empty = computed(() => specs.loaded && !specs.folders.some((f) => f.nodes.length || f.roadmap) && !specs.focusedTaskId);
usePageChat(() => empty.value);

const open = computed(() => !!(specs.focusedSpecPath || specs.focusedTaskId));
const folder = computed(() => specs.focusedSpecFolder || workspace.folders[0] || '');
</script>

<template>
  <PlanStart v-if="empty" />
  <div v-else class="plan under-bar" :class="{ 'has-page': open }">
    <SpecList v-show="!folded" class="plan__list" :style="{ '--list-width': `${width}px` }" @fold="fold(true)" />
    <div
      v-show="!folded" class="plan__edge" role="separator" aria-orientation="vertical" aria-label="Width of the list" tabindex="0"
      :aria-valuenow="width" :aria-valuemin="MIN" :aria-valuemax="MAX" @pointerdown="drag" @keydown.left.prevent="resize(width - 20)" @keydown.right.prevent="resize(width + 20)"
    />
    <button v-if="folded" type="button" class="plan__rail" title="Show the list" aria-label="Show the list" @click="fold(false)"><AppIcon name="sidebar" :size="15" /></button>

    <div class="plan__page" data-plan-pane>
      <RouterLink class="plan__back" :to="{ path: PLAN }"><AppIcon name="back" :size="13" /> All specs</RouterLink>
      <div v-if="!specs.loaded || specs.error" class="plan__state"><LoadState :of="list" failed="The specs could not be loaded."><template #default /></LoadState></div>
      <PromptPage v-if="specs.focusedTaskId" :id="specs.focusedTaskId" />
      <template v-else-if="specs.loaded">
        <RoadmapPage v-if="specs.focusedIndex" :key="specs.focusedIndex.workspace" :roadmap="specs.focusedIndex" />
        <SpecPage v-else-if="specs.focusedSpecPath && folder" :key="`${folder}\n${specs.focusedSpecPath}`" :path="specs.focusedSpecPath" :folder="folder" />
        <main v-else class="plan__none"><h1>Plan</h1><p>Choose a spec in the list to read it.</p></main>
      </template>
      <CommentNotices v-if="specs.focusedSpecPath" class="plan__comments" :path="specs.focusedSpecPath" :folder="folder" />
    </div>
  </div>
</template>

<style scoped>
.plan {
  position: relative;
  display: flex;
  flex: 1;
  min-width: 0;
  min-height: 0;
  height: 100%;
  overflow: hidden;
}
.plan__list {
  flex: none;
  width: var(--list-width);
  border-right: 1px solid var(--rule);
}
.plan__edge {
  flex: none;
  z-index: 1;
  width: 7px;
  margin: 0 -4px;
  cursor: col-resize;
  touch-action: none;
}
.plan__edge:hover,
.plan__edge:focus-visible {
  background: var(--rule-2);
}
.plan__rail {
  flex: none;
  display: flex;
  align-items: flex-start;
  justify-content: center;
  width: 30px;
  padding: calc(12px + var(--under-bar)) 0 12px;
  border: none;
  border-right: 1px solid var(--rule);
  background: var(--bg-sunk);
  color: var(--ink-3);
  cursor: pointer;
}
.plan__rail:hover {
  color: var(--ink);
}
.plan__page {
  flex: 1;
  min-width: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  padding-top: var(--under-bar);
  scroll-padding-top: var(--under-bar);
}
.plan__state {
  padding: 16px 28px 0;
}
.plan__none {
  padding: 24px 28px;
  color: var(--ink-3);
}
.plan__none h1 {
  margin: 0 0 4px;
  font-size: var(--fs-2xl);
  font-weight: var(--fw-strong);
  color: var(--ink);
}
.plan__none p {
  margin: 0;
}
.plan__comments {
  max-width: 1160px;
  margin: 0 auto;
  padding: 0 28px 32px;
}
.plan__back {
  display: none;
}
/* Shows the list or the page, whichever the address asks for. */
@media (max-width: 900px) {
  .plan__edge,
  .plan .plan__rail,
  .plan.has-page .plan__list,
  .plan:not(.has-page) .plan__page {
    display: none;
  }
  .plan:not(.has-page) .plan__list {
    display: flex !important;
    width: 100%;
    border-right: none;
  }
  .plan__back {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    margin: 12px 14px 0;
    font-size: var(--fs-base);
    color: var(--ink-2);
    text-decoration: none;
  }
  .plan__comments {
    padding: 0 14px 24px;
  }
}
</style>
