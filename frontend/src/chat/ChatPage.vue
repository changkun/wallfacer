<script setup lang="ts">
// A chat that belongs to no project, on a page of its own, or the list of all of these chats. What comes of
// it belongs to no project either, and a task that is opened from here lies over the page.
import { onBeforeUnmount, watch } from 'vue';
import { useRouter } from 'vue-router';
import { t } from '../i18n';
import { CHAT, NOTES, PROJECTS } from '../lib/links';
import { PHONE, useMedia } from '../lib/useSize';
import { FIRST, useProjectsStore } from '../projects/projects';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import OpenTask from '../task/open/OpenTask.vue';
import { useOneThing } from '../ui/bar';
import ChatHead from './ChatHead.vue';
import { useChatStore } from './chats';
import PageTalk from './PageTalk.vue';
import { usePageTalk } from './pageTalk';

const chats = useChatStore();
const projects = useProjectsStore();
const workspace = useOpenWorkspaceStore();
const router = useRouter();
const phone = useMedia(PHONE);

projects.here = FIRST;
onBeforeUnmount(() => { projects.here = null; });
// Another workspace does not have the chat.
watch(() => workspace.id, (_, before) => { if (before) void router.replace(CHAT); });

const { isBelow, history, inSight, view, withChat, choose, toggleHistory } = usePageTalk(() => FIRST);
useOneThing(() => {
  if (isBelow.value) return undefined;
  if (history.value) return { label: t('Chat'), to: withChat() };
  return phone.value ? { label: t('Projects'), to: PROJECTS } : undefined;
});
</script>

<template>
  <ChatHead v-if="!isBelow" :chat="chats.open" :history="history" @history="toggleHistory" />
  <main class="chat-page under-bar" :class="{ 'is-below': isBelow }" :inert="isBelow || undefined">
    <PageTalk ref="view" :project="FIRST" :history="history" :visible="inSight" @choose="choose" @note="router.push(NOTES)" />
  </main>
  <OpenTask />
</template>

<style scoped>
.chat-page {
  position: relative;
  display: flex;
  flex: 1;
  min-height: 0;
  overflow: hidden;
  background: var(--bg-card); /* also around the panel of an open task */
}
</style>
