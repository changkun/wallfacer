<script setup lang="ts">
// The work, the plan or the notes of a project: a pane beside the conversation, which has its own
// head at the top of the window and an edge that is pulled, or all of the page below the tabs. Each part is read on where
// it was left, also after Back. The panel of an open task has its place while there is one.
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { Project } from '../api/types';
import { asideWidth, panelRoom, vAside } from '../ui/asidePane';
import { useKeptScroll } from '../ui/keptScroll';
import PaneEdge from '../ui/PaneEdge.vue';
import TabLine, { type Tab } from '../ui/TabLine.vue';
import NotesTab from './NotesTab.vue';
import PlanTab from './PlanTab.vue';
import type { SideTab } from './sideTab';
import { useSideWidth } from './sideWidth';
import type { SideTools as Tools } from './sideTools';
import SideTools from './SideTools.vue';
import type { ProjectWork } from './work';
import WorkTab from './WorkTab.vue';

const props = defineProps<{
  project: Project;
  work: ProjectWork;
  tools: Tools;
  /** For the head of the pane; without them it is all of the page. */
  tabs?: Tab<SideTab>[];
  /** Another page lies over this one. */
  below: boolean;
}>();
const tab = defineModel<SideTab>({ required: true });
const { words, noting } = props.tools;

const pane = ref<HTMLElement | null>(null);
const { width, edge } = useSideWidth(pane);

const scroller = ref<HTMLElement | null>(null);
const content = ref<HTMLElement | null>(null);
const kept = useKeptScroll('projectScroll');
// What was read comes a moment after the page. A person who scrolls meanwhile is not taken away.
let to = kept.before ?? 0;
let sizes: ResizeObserver | undefined;
function reach() {
  const el = scroller.value;
  if (!el || !to) return;
  el.scrollTop = to;
  if (Math.abs(el.scrollTop - to) < 1) give();
}
function give() { to = 0; }
onMounted(() => {
  kept.follow(scroller.value!);
  if (typeof ResizeObserver !== 'undefined') {
    sizes = new ResizeObserver(reach);
    sizes.observe(content.value!);
  }
  reach();
});
onBeforeUnmount(() => sizes?.disconnect());

const tops = new Map<SideTab, number>();
watch(tab, async (now, before) => {
  tops.set(before, scroller.value?.scrollTop ?? 0);
  await nextTick();
  if (scroller.value) scroller.value.scrollTop = 0;
  to = tops.get(now) ?? 0;
  reach();
});
</script>

<template>
  <aside
    ref="pane" v-aside="!!tabs && !below" class="project-side" :class="{ 'project-side--low': tabs && !asideWidth && !below, 'project-side--alone': !tabs }" 
    :style="tabs && width ? { width: `${width}px` } : undefined" :aria-label="tabs ? t('Project') : undefined" :inert="panelRoom > 0 || undefined"
  >
    <PaneEdge v-if="tabs" class="project-side__edge" :edge="edge" label="Project width" />
    <header v-if="tabs" class="project-side__head">
      <TabLine v-model="tab" class="project-side__tabs" label="Project" :tabs="tabs" />
      <SideTools :of="tools" :closed="!!project.closed" />
    </header>
    <div ref="scroller" class="project-side__scroll" @wheel.passive="give" @touchmove.passive="give">
      <div ref="content" class="project-side__content">
        <WorkTab v-if="tab === 'work'" :work="work" :words="words" />
        <PlanTab v-else-if="tab === 'plan'" :project="project.id" :words="words" />
        <NotesTab v-else v-model:noting="noting" :project="project.id" :words="words" :closed="!!project.closed" />
      </div>
    </div>
  </aside>
</template>

<style scoped>
.project-side {
  --row-reach: 8px;
  position: relative;
  display: flex;
  flex: none;
  flex-direction: column;
  box-sizing: border-box;
  width: clamp(340px, 37%, 432px);
  margin-left: auto;
  min-height: 0;
  border-left: 1px solid var(--rule);
  background: var(--bg);
}
.project-side__edge {
  position: absolute;
  inset: 0 auto 0 calc(-1px - var(--reach-before, 3px)); /* from inside of the hairline */
  margin: 0;
}
/* An open task lies over all of it. */
.project-side[inert] {
  visibility: hidden;
}
:is(.project-side--low, .project-side--alone) {
  padding-top: var(--under-bar);
}
.project-side--alone {
  flex: 1;
  width: auto;
  min-width: 0;
  margin-left: 0;
  border-left: none;
}
.project-side__head {
  display: flex;
  flex: none;
  align-items: center;
  gap: 4px;
  height: var(--h-topbar);
  padding: 0 14px 0 8px; /* the words of the tabs begin where what is below them does */
}
.project-side__tabs {
  flex: 1;
}
.project-side__scroll {
  flex: 1;
  min-height: 0;
  overflow: hidden auto;
  overscroll-behavior-y: contain;
}
.project-side__content {
  padding: 0 18px 24px;
}
.project-side--alone .project-side__content {
  max-width: 640px;
  margin: 0 auto;
  padding: 6px 18px calc(24px + var(--foot-room, 0px));
}
@media (max-width: 860px) {
  .project-side--alone .project-side__content {
    padding-inline: var(--phone-side);
  }
}
/* It begins where the board does, whose list it is on a phone. */
@media (max-width: 768px) {
  .project-side--alone .project-side__content {
    padding-top: 0;
  }
}
</style>
