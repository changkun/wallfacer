<script setup lang="ts">
// The list of specs, and beside it the spec, the roadmap or the prompt that the address names,
// or what can be done next while it names none. On a narrow screen it is the list or the page.
import { computed, onMounted } from 'vue';
import { useRoute } from 'vue-router';
import { t } from '../i18n';
import { watchThemeReinit } from '../ui/diagram/diagrams';
import { SPECS } from '../lib/links';
import { basename } from '../lib/paths';
import { NARROW, useMedia } from '../lib/useSize';
import { useFileComments } from '../comments/fileComments';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useOrganizationsNow } from '../stores/organizations';
import { useSpecStore } from '../stores/specs';
import { useOneThing } from '../ui/bar';
import LoadState from '../ui/LoadState.vue';
import PaneEdge from '../ui/PaneEdge.vue';
import PaneRail from '../ui/PaneRail.vue';
import { usePaneWidth } from '../ui/paneWidth';
import { vSideList } from '../ui/sideList';
import CommentNotices from './CommentNotices.vue';
import MoveSpecs from './MoveSpecs.vue';
import NextSteps from './NextSteps.vue';
import PromptPage from './PromptPage.vue';
import RoadmapPage from './RoadmapPage.vue';
import SpecList from './SpecList.vue';
import SpecPage from './SpecPage.vue';
import { useSpecsLoad } from './specsLoad';
import { usePlanAddress } from './usePlanAddress';

defineProps<{ /** There is no list to show. */ nothing: boolean }>();
/** What is looked for in the list. */
const words = defineModel<string>('words', { required: true });

const route = useRoute();
const auth = useAuthStore();
const config = useConfigStore();
const workspace = useOpenWorkspaceStore();
const specs = useSpecStore();

usePlanAddress();
const pane = usePaneWidth({ width: 'wallfacer-spec-sidebar-width', folded: 'wallfacer-spec-tree-collapsed' }, 280);
const { width, folded, fold } = pane;
/** The list and what is open in it take turns. */
const narrow = useMedia(NARROW);

useFileComments();
useOrganizationsNow();
onMounted(() => {
  watchThemeReinit();
  if (!config.server) void config.load();
  if (!auth.loaded) void auth.fetchMe();
});

const list = useSpecsLoad();
const empty = computed(() => specs.none && !specs.focusedTaskId);

const open = computed(() => empty.value || !!(specs.focusedSpecPath || specs.focusedTaskId || route.query.view === 'next'));
useOneThing(() => (open.value && !empty.value ? { label: t('All specs'), to: SPECS } : undefined));
/** The repositories with a folder of specs that nobody sees, because those in the app count. */
const unseen = computed(() => Object.entries(workspace.specsAt).filter(([, at]) => at.found).map(([repository]) => repository));
const folder = computed(() => specs.focusedSpecFolder || workspace.folders[0] || '');
</script>

<template>
  <div class="plan under-bar" :class="{ 'has-page': open }">
    <template v-if="!nothing">
      <SpecList v-show="!folded" v-model:words="words" v-side-list="!narrow" class="plan__list" :class="{ 'side-list': !narrow }" :style="{ '--list-width': `${width}px` }" @fold="fold(true)" />
      <PaneEdge v-show="!folded" class="plan__edge" :edge="pane.edge" />
      <PaneRail class="plan__rail" :pane="pane" />
    </template>

    <div class="plan__page" data-plan-pane>
      <MoveSpecs v-for="repository in unseen" :key="repository" class="plan__unseen" :repository="repository">
        The specs in <code>{{ basename(repository) }}/specs</code> are hidden, because the app has others.
      </MoveSpecs>
      <div v-if="!specs.loaded || specs.error" class="plan__state"><LoadState :of="list" failed="The specs could not be loaded."><template #default /></LoadState></div>
      <PromptPage v-if="specs.focusedTaskId" :id="specs.focusedTaskId" />
      <template v-else-if="specs.loaded">
        <RoadmapPage v-if="specs.focusedIndex" :key="specs.focusedIndex.workspace" :roadmap="specs.focusedIndex" />
        <SpecPage v-else-if="specs.focusedSpecPath && folder" :key="`${folder}\n${specs.focusedSpecPath}`" :path="specs.focusedSpecPath" :folder="folder" />
        <NextSteps v-else :without-specs="empty" />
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
  width: var(--list-width);
}
.plan__page {
  flex: 1;
  min-width: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  padding-top: var(--under-bar);
  padding-bottom: var(--foot-room);
  scroll-padding: var(--under-bar) 0 var(--foot-room);
}
.plan__state {
  padding: 16px 28px 0;
}
.plan__unseen {
  margin: 16px 28px 0;
  font-size: var(--fs-base);
  color: var(--ink-2);
}
.plan__comments {
  box-sizing: border-box;
  width: 100%;
  max-width: 1116px;
  margin: 0 auto;
  padding: 0 28px 32px;
}
/* As wide as the text, where that has a column beside it. */
.plan__page:has(.has-side) > .plan__comments {
  padding-right: calc(28px + 300px);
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
  }
  .plan__comments {
    padding: 0 14px 24px;
  }
  .plan__unseen {
    margin: 12px 14px 0;
  }
}
</style>
