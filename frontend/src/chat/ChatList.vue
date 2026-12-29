<script setup lang="ts">
// The chats of the workspace by their last message, each with what came of it, and the archived ones.
import { computed, ref } from 'vue';
import type { ChatSession } from '../api/types';
import { dateTime } from '../lib/format';
import { vScrollFade as vScrollfade } from '../lib/scrollFade';
import { useNow } from '../lib/useNow';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useDialogStore } from '../ui/dialog';
import EmptyPage from '../ui/EmptyPage.vue';
import LoadState from '../ui/LoadState.vue';
import { useGlide } from '../ui/motion';
import RenameField from '../ui/RenameField.vue';
import { byAge, newestFirst } from './chatList';
import { useChatStore } from './chats';
import { useOutcomes } from './outcome';
import { NEW } from './talks';

defineProps<{ /** It is the page, and none is open beside it. What can be done with a chat is in the menu of the open one. */ alone?: boolean }>();
const emit = defineEmits<{ close: []; chosen: [] }>();

const chats = useChatStore();
const dialog = useDialogStore();
const now = useNow();
const outcomes = useOutcomes();
const groups = computed(() => byAge(chats.shown, now.value));
const list = ref<HTMLElement | null>(null);
useGlide(list, 'chat', () => groups.value.map((g) => g.chats.map((c) => c.id).join()).join('|'));

function choose(id: string) {
  chats.choose(id);
  emit('chosen');
}

/** A row is one line; what came of the chat is in its tooltip, and a dot says that something waits. */
const titleOf = ({ id, updated }: ChatSession) => [chats.nameOf(id), outcomes.value.get(id)?.text, dateTime(updated, now.value)].filter(Boolean).join('\n');

const renaming = ref('');
const showArchive = ref(false);
const archived = computed(() => newestFirst(chats.archived));

const key = (chat: ChatSession) => chat.id;
const archiving = useAction((chat: ChatSession) => chats.setArchived(chat.id, true), {
  failed: 'The chat was not archived.', done: (_, chat) => `“${chats.nameOf(chat.id)}” was archived.`, undo: (_, chat) => chats.setArchived(chat.id, false), key,
});
const restoring = useAction(async (chat: ChatSession) => {
  await chats.setArchived(chat.id, false);
  choose(chat.id);
}, { failed: 'The chat was not restored.', key });
const deleting = useAction((chat: ChatSession) => chats.remove(chat.id), { failed: 'The chat was not deleted.', key });
async function remove(chat: ChatSession) {
  const sure = await dialog.confirm({
    title: 'Delete chat?', message: `“${chats.nameOf(chat.id)}” will be permanently deleted.`, confirmLabel: 'Delete', danger: true,
  });
  if (sure) void deleting.run(chat);
}
</script>

<template>
  <nav class="chats" aria-label="Chats">
    <div ref="list" v-scrollfade class="chats__scroll">
      <header v-if="!alone" class="chats__head frost">
        <button type="button" class="btn quiet block chats__new" aria-label="New chat" :aria-current="chats.open === NEW || undefined" @click="choose(NEW)"><AppIcon name="add" :size="14" /> New</button>
        <button type="button" class="icon-btn" aria-label="Hide chats" title="Hide chats" @click="emit('close')"><AppIcon name="sidebar" /></button>
      </header>
      <LoadState :of="chats.list" failed="The chats could not be loaded." :is-empty="() => !groups.length">
        <section v-for="group in groups" :key="group.label" :aria-label="group.label">
          <h2 class="eyebrow chats__age">{{ group.label }}</h2>
          <ul>
            <li v-for="chat in group.chats" :key="chat.id" :data-chat="chat.id" class="chats__row" :class="{ on: !alone && chat.id === chats.open }">
              <RenameField
                v-if="renaming === chat.id" :name="chats.nameOf(chat.id)" label="Chat name" failed="The chat was not renamed."
                :rename="(to) => chats.rename(chat.id, to)" @done="renaming = ''"
              />
              <template v-else>
                <button type="button" class="chats__name" :aria-current="(!alone && chat.id === chats.open) || undefined" :title="titleOf(chat)" @click="choose(chat.id)">
                  <span class="chats__words">{{ chats.nameOf(chat.id) }}</span>
                  <span v-if="outcomes.has(chat.id)" class="chats__hidden">{{ outcomes.get(chat.id)!.text }}</span>
                  <AppIcon v-if="chats.isAnswering(chat.id)" name="spinner" :size="13" /><span v-if="chats.isAnswering(chat.id)" class="chats__hidden">Answering</span>
                  <span v-else-if="chats.known(chat.id)?.unread" class="chats__dot"><span class="chats__hidden">Unread</span></span>
                  <span v-else-if="outcomes.get(chat.id)?.waits" class="chats__dot chats__dot--waits" />
                </button>
                <span v-if="!alone" class="chats__tools">
                  <button type="button" class="icon-btn sm" :aria-label="`Rename “${chats.nameOf(chat.id)}”`" title="Rename" @click="renaming = chat.id"><AppIcon name="edit" :size="13" /></button>
                  <button
                    type="button" class="icon-btn sm" :aria-label="`Archive “${chats.nameOf(chat.id)}”`" :title="chats.isAnswering(chat.id) ? 'Stop the answer first' : 'Archive'"
                    :disabled="chats.isAnswering(chat.id) || archiving.busy(chat.id)" @click="archiving.run(chat)"
                  ><AppIcon name="archive" :size="13" /></button>
                </span>
              </template>
            </li>
          </ul>
        </section>
        <template #empty>
          <EmptyPage v-if="alone" line="No chats yet"><button type="button" class="btn" aria-label="New chat" @click="choose(NEW)">New</button></EmptyPage>
          <p v-else class="chats__none">No chats yet</p>
        </template>
      </LoadState>
    </div>
    <footer v-if="archived.length" class="chats__archive">
      <button type="button" class="btn quiet" :aria-expanded="showArchive" @click="showArchive = !showArchive">
        <AppIcon :name="showArchive ? 'chevron-down' : 'chevron-right'" :size="12" /> Archived <span class="count">{{ archived.length }}</span>
      </button>
      <ul v-if="showArchive">
        <li v-for="chat in archived" :key="chat.id" class="chats__row">
          <span class="chats__name chats__name--old" :title="chats.nameOf(chat.id)"><span class="chats__words">{{ chats.nameOf(chat.id) }}</span></span>
          <button type="button" class="icon-btn sm" :aria-label="`Restore “${chats.nameOf(chat.id)}”`" title="Restore" :disabled="restoring.busy(chat.id)" @click="restoring.run(chat)"><AppIcon name="restore" :size="13" /></button>
          <button type="button" class="icon-btn sm danger" :aria-label="`Delete “${chats.nameOf(chat.id)}”`" title="Delete" :disabled="deleting.busy(chat.id)" @click="remove(chat)"><AppIcon name="trash" :size="13" /></button>
        </li>
      </ul>
    </footer>
  </nav>
</template>

<style scoped>
.chats {
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: 100%;
}
.chats__head {
  --frost-on: var(--bg);
  position: sticky;
  top: 0;
  display: flex;
  align-items: center;
  gap: 4px;
  margin: 0 -8px;
  padding: 8px;
}
/* It stands on the edge of the names. */
.chats__new.chats__new {
  flex: 1;
  min-width: 0;
  padding: 0 8px;
}
.chats__scroll {
  flex: 1;
  min-height: 0;
  padding: var(--under-bar) 8px calc(8px + var(--foot-room));
  scroll-padding: calc(var(--under-bar) + 44px) 0 var(--foot-room);
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.chats__age {
  margin: 6px 8px 4px;
}
.chats section + section {
  margin-top: 14px;
}
.chats ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.chats__row {
  display: flex;
  align-items: center;
  gap: 2px;
  min-height: var(--h-control);
  padding-right: 4px;
  border-radius: var(--r-sm);
}
.chats__row:hover {
  background: var(--bg-hover);
}
.chats__row.on {
  background: var(--bg-active);
}
.chats__name {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 8px;
  min-width: 0;
  min-height: var(--touch);
  padding: 6px 4px 6px 8px;
  border: none;
  background: none;
  font: inherit;
  font-size: var(--fs-base);
  color: var(--ink-2);
  text-align: left;
  cursor: pointer;
}
.on > .chats__name {
  color: var(--ink);
}
.chats__name--old {
  cursor: default;
}
.chats__words {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.chats__dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
}
.chats__dot--waits {
  background: var(--gold);
}
.chats__hidden {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
}
/* Out of the way until the row is pointed at; always there for a finger. */
@media (hover: hover) {
  .chats__row:not(:hover, :focus-within) > .chats__tools {
    position: absolute;
    width: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
}
.chats__tools {
  display: flex;
  flex: none;
}
.chats__none {
  margin: 12px 10px;
  font-size: var(--fs-base);
  color: var(--ink-3);
}
/* Its arrow begins where the names of the chats do. */
.chats__archive > .btn {
  margin-left: calc(8px - var(--beside));
}
.chats__archive > ul {
  animation: rise var(--dur-in) var(--ease-fluid);
}
.chats__archive {
  max-height: 40%;
  padding: 6px 8px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  border-top: 1px solid var(--rule);
}
</style>
