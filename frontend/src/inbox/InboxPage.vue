<script setup lang="ts">
// What waits for the person in all of their workspaces, the newest first. A task that is opened
// from here lies over the page, which stays as it was left. Below them is what the person was told.
import { computed, onMounted } from 'vue';
import { onBeforeRouteLeave, RouterLink, useRouter } from 'vue-router';
import { t } from '../i18n';
import { BOARD, INBOX, taskIn, workspaceSettings } from '../lib/links';
import { useNow } from '../lib/useNow';
import { PHONE, useMedia } from '../lib/useSize';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import OpenTask from '../task/open/OpenTask.vue';
import { useIsBelow } from '../task/open/place';
import AppIcon from '../ui/AppIcon.vue';
import { barIsTight, useBarCommands } from '../ui/bar';
import EmptyPage from '../ui/EmptyPage.vue';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useInboxStore } from './inbox';
import InboxCard from './InboxCard.vue';
import InboxRow from './InboxRow.vue';
import NoticeList from './NoticeList.vue';

const { inbox, reload } = useInboxStore();
const workspaces = useWorkspacesStore();
const now = useNow();
const isPhone = useMedia(PHONE);
const unread = computed(() => inbox.data.value?.unread.map((id) => workspaces.nameOf(id) || t('a workspace')).join(t(', ')));
// The answer can be a minute old.
onMounted(() => { if (!inbox.loading.value) void reload(); });

/** Where the person says what comes here from outside. Without a folder there is no such page. */
const here = useOpenWorkspaceStore();
const sources = computed(() => (here.folders.length ? workspaceSettings('inbox') : undefined));
const router = useRouter();
useBarCommands(() => (sources.value ? [{ id: 'inbox-sources', label: t('Inbox sources'), icon: 'settings', run: () => { void router.push(sources.value!); } }] : []));

const isBelow = useIsBelow();
onBeforeRouteLeave((to) => (to.path === BOARD && taskIn(to) ? { path: INBOX, query: to.query } : true));
</script>

<template>
  <div class="inbox even-steps under-bar" :class="{ 'is-below': isBelow }" :inert="isBelow || undefined">
    <PageFrame>
      <template v-if="sources" #actions><RouterLink v-if="!barIsTight" class="icon-btn" :to="sources" aria-label="Inbox sources" title="Inbox sources"><AppIcon name="settings" /></RouterLink></template>
      <LoadState :of="inbox" failed="The Inbox could not be loaded." :is-empty="(all) => !all.items.length && !all.unread.length" :lines="8">
        <template #default="{ value }">
          <p v-if="unread" class="inbox__unread" role="status"><AppIcon name="alert" :size="14" /> <span>Items from {{ unread }} could not be loaded.</span></p>
          <ul v-if="value.items.length" :class="isPhone ? 'list-cards inbox__cards' : 'list-rows inbox__rows'" aria-label="Inbox">
            <component :is="isPhone ? InboxCard : InboxRow" v-for="item in value.items" :key="`${item.workspace} ${item.id}`" :item="item" :now="now" @changed="reload" />
          </ul>
        </template>
        <template #empty><EmptyPage line="Nothing waits for you" /></template>
      </LoadState>
      <NoticeList />
    </PageFrame>
  </div>
  <OpenTask />
</template>

<style scoped>
/* It scrolls by itself, so that it is where it was when a task over it is closed. */
.inbox {
  flex: 1;
  min-height: 0;
  padding-top: var(--under-bar);
  padding-right: var(--panel-room, 0px);
  padding-bottom: var(--foot-room);
  overflow: hidden auto;
  overscroll-behavior-y: contain;
  scroll-padding: var(--under-bar) 0 var(--foot-room);
  container: inbox / inline-size;
}
/* The columns are those of all rows, so that places, times and steps stand below each other. */
.inbox__rows {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto auto auto;
  column-gap: var(--gap-inline);
}
@container inbox (max-width: 600px) {
  .inbox__rows {
    grid-template-columns: auto minmax(0, 1fr) auto auto; /* without the place, see InboxRow */
  }
}
/* No words of the page stand above them, so they end where the bar at the foot does. */
.inbox__cards {
  margin-inline: 0;
}
.inbox__unread {
  display: flex;
  align-items: flex-start;
  gap: var(--gap-inline);
  margin: 0 0 12px;
  padding-block: calc((var(--h-control) - 1.5em) / 2);
  color: var(--ink-3);
  line-height: 1.5;
}
.inbox__unread > svg {
  flex: none;
  height: 1.5em;
  color: var(--warn-ink);
}
</style>
