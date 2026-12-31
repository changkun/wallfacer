<script setup lang="ts">
// One project: its conversation, and beside it its work, its plan and its notes. In a window without the room
// for both they take turns, by the tabs in the bar or, on a phone, in the bar at its foot. A task that is
// opened from here lies over the page, which stays as it was left.
import { computed, watch } from 'vue';
import type { ChangeSize, Project } from '../api/types';
import { useChatStore } from '../chat/chats';
import PageTalk from '../chat/PageTalk.vue';
import { usePageTalk } from '../chat/pageTalk';
import { isNew } from '../chat/talks';
import { t } from '../i18n';
import { PROJECTS } from '../lib/links';
import { ONE_PANE, PHONE, useMedia } from '../lib/useSize';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import NewTaskDialog from '../task/NewTaskDialog.vue';
import OpenTask from '../task/open/OpenTask.vue';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useBarCommands, useOneThing, usePartsAtFoot } from '../ui/bar';
import EmptyPage from '../ui/EmptyPage.vue';
import FootButton from '../ui/FootButton.vue';
import type { IconName } from '../ui/icons';
import { useResource } from '../ui/resource';
import TabLine from '../ui/TabLine.vue';
import { useProgress } from './progress';
import ProjectHead from './ProjectHead.vue';
import ProjectSide from './ProjectSide.vue';
import { useProjectsStore } from './projects';
import { TABS, useSideTab, type PageTab, type SideTab } from './sideTab';
import SideFilter from './SideFilter.vue';
import { useSideTools } from './sideTools';
import SideTools from './SideTools.vue';
import { useProjectWork } from './work';

const props = defineProps<{ project: Project }>();
const id = () => props.project.id;

const chats = useChatStore();
const projects = useProjectsStore();
const tasks = useTaskStore();
const ui = useUiStore();
const phone = useMedia(PHONE);
const narrow = useMedia(ONE_PANE);

const { tab, tabs } = useSideTab(id, narrow);
const side = computed<SideTab>({ get: () => (tab.value === 'chat' ? 'work' : tab.value), set: (to) => { tab.value = to; } });

// --- The conversation ------------------------------------------------------------

const { isBelow, history, inSight, listed, view, withChat, choose, toggleHistory } = usePageTalk(id, () => !narrow.value || tab.value === 'chat');
const reopening = useAction(() => projects.change(id(), { closed: false }), { failed: t('The project was not reopened.') });

// --- What is beside it -----------------------------------------------------------

const worked = computed(() => tasks.tasks.filter((t) => t.worktree_paths).map((t) => t.id + t.updated_at).sort().join());
const sizes = useResource<Record<string, ChangeSize>>(
  async (signal) => (worked.value ? (await call('GET /tasks/sizes', { signal })).sizes : {}),
  { reloadOn: [worked] },
);
const work = useProjectWork(id, (task) => sizes.data.value?.[task]);
const progress = useProgress(id, work.cards);
const tools = useSideTools(id, tab);
/** The field for a note is under its tab, which opens a moment later and begins without it. */
let wantsNote = false;
function note() {
  wantsNote = side.value !== 'notes';
  if (wantsNote) side.value = 'notes';
  else tools.noting.value = true;
}
watch(tab, (now) => {
  if (wantsNote && now === 'notes') tools.noting.value = true;
  wantsNote = false;
});
const lineOf = <T extends PageTab>(of: readonly T[]) => of.map((t) => ({ id: t, label: TABS[t], waits: t === 'work' && narrow.value ? work.waiting.value.length : undefined }));
/** None is open while the other chats are listed. */
const open = computed(() => (history.value && tab.value === 'chat' ? undefined : tab.value));
const besides = computed(() => lineOf((['work', 'plan', 'notes'] as const)));

useOneThing(() => (isBelow.value ? undefined : history.value ? { label: t('Chat'), to: withChat() } : phone.value || projects.several ? { label: t('Projects'), to: PROJECTS } : undefined));
const ICONS: Record<PageTab, IconName> = { chat: 'chat', work: 'board', plan: 'plan', notes: 'notes' };
usePartsAtFoot(() => (isBelow.value || !phone.value ? undefined : {
  label: t('Project'), parts: lineOf(tabs.value).map((it) => ({ ...it, icon: ICONS[it.id] })), open: open.value, choose: (id) => { tab.value = id as PageTab; },
}));
useBarCommands(() => (isBelow.value || !phone.value || tab.value === 'chat' ? [] : [
  { id: 'filter', label: t('Filter'), icon: 'filter', checked: tools.filters.value || undefined, run: () => tools.filter(!tools.filters.value) },
  ...tools.more.value.map((item) => ({ ...item, run: () => tools.go(item.id) })),
]));
</script>

<template>
  <ProjectHead v-if="!isBelow" :project="project" :progress="narrow ? undefined : progress" :history="history" @history="toggleHistory">
    <TabLine v-if="narrow && !phone" :model-value="open" class="project-tabs" label="Project" :tabs="lineOf(tabs)" @update:model-value="tab = $event" />
    <template #tools>
      <SideTools v-if="narrow && !phone && tab !== 'chat'" :of="tools" :closed="!!project.closed" />
      <div v-else-if="phone && tools.filters.value" class="topbar__yields topbar__alone">
        <SideFilter :of="tools" />
        <button type="button" class="icon-btn" aria-label="Close filter" title="Close filter" @click="tools.filter(false)"><AppIcon name="close" /></button>
      </div>
    </template>
  </ProjectHead>
  <main class="project under-bar" :class="{ 'is-below': isBelow }" :inert="isBelow || undefined">
    <FootButton v-if="phone && !isBelow && tools.add.value && tab !== 'notes' && !project.closed" :label="tools.add.value.label" @press="tools.add.value.run()" />
    <PageTalk v-show="!narrow || tab === 'chat'" ref="view" :project="project.id" :history="history" :visible="inSight" :closed="!!project.closed" @choose="choose" @note="note">
      <template v-if="project.closed && isNew(chats.open) && listed" #default>
        <EmptyPage v-show="!history" class="project__closed" line="This project is closed">
          <button type="button" class="btn" :disabled="reopening.busy()" @click="reopening.run()">Reopen</button>
        </EmptyPage>
      </template>
    </PageTalk>
    <ProjectSide v-if="!narrow || tab !== 'chat'" v-model="side" :project="project" :work="work" :tools="tools" :tabs="narrow ? undefined : besides" :below="isBelow" />
  </main>

  <OpenTask />
  <NewTaskDialog :open="ui.newTask" @close="ui.newTask = false" />
</template>

<style scoped>
.project {
  position: relative;
  display: flex;
  flex: 1;
  min-height: 0;
  overflow: hidden;
}
/* The ground of the conversation goes on around the panel of an open task. */
.project:has(> .project-side[inert]) {
  background: var(--bg-card);
}
.project__closed {
  margin: auto;
}
.project-tabs {
  flex: 0 1 auto;
}
</style>
