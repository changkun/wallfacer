<script setup lang="ts">
// One project: its conversation, and beside it its work, its plan and its notes. In a window without the room
// for both they take turns, by the tabs in the bar or, on a phone, below it. A task that is
// opened from here lies over the page, which stays as it was left.
import { computed, nextTick, ref, watch } from 'vue';
import { onBeforeRouteLeave, useRoute, useRouter, type RouteLocationNormalized } from 'vue-router';
import type { ChangeSize, Project } from '../api/types';
import ChatHistory from '../chat/ChatHistory.vue';
import { useChatStore } from '../chat/chats';
import { usePageChat } from '../chat/chatWindow';
import ConversationView from '../chat/ConversationView.vue';
import { useOutgoing } from '../chat/outgoing';
import { isNew } from '../chat/talks';
import { t } from '../i18n';
import { BOARD, PROJECTS, taskIn } from '../lib/links';
import { ONE_PANE, PHONE, useMedia } from '../lib/useSize';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import NewTaskDialog from '../task/NewTaskDialog.vue';
import OpenTask from '../task/open/OpenTask.vue';
import { useIsBelow } from '../task/open/place';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useBarCommands, useBarOnCard, useOneThing } from '../ui/bar';
import EmptyPage from '../ui/EmptyPage.vue';
import { useResource } from '../ui/resource';
import TabLine from '../ui/TabLine.vue';
import BeforeChat from './BeforeChat.vue';
import { useOpenChat } from './openChat';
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

const route = useRoute();
const router = useRouter();
const chats = useChatStore();
const projects = useProjectsStore();
const tasks = useTaskStore();
const ui = useUiStore();
const phone = useMedia(PHONE);
const narrow = useMedia(ONE_PANE);

/** Whether a task lies over the page. */
const isBelow = useIsBelow();
// Wherever a link here has a task open, it does so over this page.
function overHere(to: RouteLocationNormalized) {
  if (to.path !== BOARD || !taskIn(to)) return true;
  return { path: route.path, query: { ...(route.query.chat && { chat: route.query.chat }), ...to.query } };
}
onBeforeRouteLeave(overHere);

const { tab, tabs } = useSideTab(id, narrow);
const history = computed(() => route.query.view === 'history');
const seesChat = computed(() => !isBelow.value && (!narrow.value || tab.value === 'chat'));
const side = computed<SideTab>({ get: () => (tab.value === 'chat' ? 'work' : tab.value), set: (to) => { tab.value = to; } });

// --- The conversation ------------------------------------------------------------

const { nameOf, asksForNew } = useOpenChat(id);
usePageChat(() => !isBelow.value);
useBarOnCard(() => seesChat.value && !phone.value);

const talk = ref<InstanceType<typeof ConversationView> | null>(null);
const wantsFocus = ref(false);
watch([wantsFocus, () => seesChat.value && !history.value], async ([wants, sees]) => {
  if (!wants || !sees) return;
  wantsFocus.value = false;
  await nextTick();
  talk.value?.focus();
}, { flush: 'post' });

// Asked for in the navigation, from this page or from another one. On a phone the keyboard would
// cover the ways to begin.
watch(() => ui.newChat === id() && asksForNew.value && !isBelow.value, (asked) => {
  if (!asked) return;
  ui.newChat = null;
  if (!phone.value) wantsFocus.value = true;
}, { immediate: true });

/** The address of the page with the conversation in it, on a chat that is named. */
function withChat(chat?: string) {
  const { view: _view, chat: named, tab: open, ...rest } = route.query;
  return { path: route.path, query: { ...rest, ...(!narrow.value && open && { tab: open }), ...(chat ? { chat: nameOf(chat) } : named && { chat: named }) } };
}
function show(chat: string) {
  if (chat !== chats.open) chats.choose(chat);
  if (history.value || !seesChat.value) void router.replace(withChat(chat));
}
function chosen(chat: string) {
  void router.replace(withChat(chat));
  if (isNew(chat) && !phone.value) wantsFocus.value = true;
}
function toggleHistory() {
  if (!history.value) { void router.push({ path: route.path, query: { ...withChat().query, view: 'history' } }); return; }
  const to = router.resolve(withChat());
  if (router.options.history.state.back === to.fullPath) router.back();
  else void router.replace(to);
}
const { listed } = useOutgoing({
  active: () => !isBelow.value,
  choose: show,
  forSaying: () => { show(chats.open); return { key: chats.open, spec: '' }; },
  focus: () => { wantsFocus.value = true; },
});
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

useOneThing(() => (isBelow.value ? undefined : history.value ? { label: t('Chat'), to: withChat() } : projects.several ? { label: t('Projects'), to: PROJECTS } : undefined));
useBarCommands(() => (isBelow.value || !phone.value || tab.value === 'chat' ? [] : [
  { id: 'filter', label: t('Filter'), icon: 'filter', checked: tools.filters.value || undefined, run: () => tools.filter(!tools.filters.value) },
  ...tools.more.value.map((item) => ({ ...item, run: () => tools.go(item.id) })),
]));
</script>

<template>
  <ProjectHead v-if="!isBelow" :project="project" :progress="narrow ? undefined : progress" :history="history" @history="toggleHistory">
    <TabLine v-if="narrow && !phone" :model-value="open" class="project-tabs" label="Project" :tabs="lineOf(tabs)" @update:model-value="tab = $event" />
    <template #tools><SideTools v-if="narrow && !phone && tab !== 'chat'" :of="tools" :closed="!!project.closed" /></template>
  </ProjectHead>
  <main class="project under-bar" :class="{ 'is-below': isBelow, 'project--phone': phone }" :inert="isBelow || undefined">
    <div v-if="phone" class="project__tabs">
      <SideFilter v-if="tools.filters.value" class="project__filter" :of="tools" />
      <TabLine v-else :model-value="open" class="project-tabs" label="Project" :tabs="lineOf(tabs)" @update:model-value="tab = $event" />
      <button v-if="tools.add.value && tab !== 'notes' && !project.closed" type="button" class="icon-btn" :aria-label="tools.add.value.label" :title="tools.add.value.label" @click="tools.add.value.run()"><AppIcon name="add" /></button>
    </div>
    <section v-show="!narrow || tab === 'chat'" class="project__chat" aria-label="Chat">
      <div v-if="history" class="project__history"><ChatHistory :closed="!!project.closed" @choose="chosen" /></div>
      <EmptyPage v-if="project.closed && isNew(chats.open) && listed" v-show="!history" class="project__closed" line="This project is closed">
        <button type="button" class="btn" :disabled="reopening.busy()" @click="reopening.run()">Reopen</button>
      </EmptyPage>
      <ConversationView v-else v-show="!history" ref="talk" :chat="chats.open" :visible="seesChat && !history" start="What should we work on?">
        <template #new><BeforeChat :project="project.id" @note="note" /></template>
      </ConversationView>
    </section>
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
.project__chat {
  --talk-top: var(--under-bar);
  --talk-ground: var(--bg-card);
  --talk-width: 640px;
  --talk-side: 20px;
  --cover: var(--bg-card);
  position: relative;
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  max-width: calc(100% - var(--panel-room, 0px)); /* An open task lies over the pane beside it. */
  min-height: 0;
  background: var(--bg-card);
}
.project__history {
  flex: 1;
  min-height: 0;
  padding: var(--talk-top) 0 var(--foot-room, 0px);
  overflow: hidden auto;
  overscroll-behavior-y: contain;
}
.project__closed {
  margin: auto;
}
.project-tabs {
  flex: 0 1 auto;
}
.project--phone {
  flex-direction: column;
  padding-top: var(--under-bar);
}
.project--phone > .project-side {
  padding-top: 0; /* The tabs are between the bar and this. */
}
.project--phone > .project__chat {
  --talk-top: 0px;
  --talk-side: 16px;
  --talk-ground: var(--bg); /* that of the bar above it and of the field at the foot */
  background: var(--bg);
}
.project__filter {
  flex: 1;
}
/* A finger presses all of the line, and its ground does not touch the edge of that. */
.project__filter > :deep(.search-field) {
  border-block: 4px solid transparent;
  background-clip: padding-box;
}
.project__tabs {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 48px;
  padding: 0 4px 0 8px; /* as in the pane, see ProjectSide */
  border-bottom: 1px solid var(--rule);
}
</style>
