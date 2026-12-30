<script setup lang="ts">
// The chats of a project by their last message, each with what came of it, and those that were put
// away. A press on one opens it.
import { computed, ref } from 'vue';
import type { ChatSession } from '../api/types';
import { dateTime, sinceDay } from '../lib/format';
import { useNow } from '../lib/useNow';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import { useDialogStore } from '../ui/dialog';
import EmptyPage from '../ui/EmptyPage.vue';
import LoadState from '../ui/LoadState.vue';
import { useGlide } from '../ui/motion';
import RenameField from '../ui/RenameField.vue';
import SearchField from '../ui/SearchField.vue';
import { useChatActions, useChatCost, type ChatAction } from './chatActions';
import { byAge, newestFirst } from './chatList';
import { useChatStore } from './chats';
import { useOutcomes } from './outcome';
import { NEW } from './talks';

defineProps<{ /** No chat can begin here. */ closed?: boolean }>();
const emit = defineEmits<{ choose: [chat: string] }>();

const chats = useChatStore();
const dialog = useDialogStore();
const now = useNow();
const outcomes = useOutcomes();

const words = ref('');
const found = (chat: ChatSession) => words.value.toLowerCase().split(/\s+/).every((word) => chats.nameOf(chat.id).toLowerCase().includes(word));
const groups = computed(() => byAge(chats.shown.filter(found), now.value));
const archived = computed(() => newestFirst(chats.archived.filter(found)));
const list = ref<HTMLElement | null>(null);
useGlide(list, 'chat', () => groups.value.map((g) => g.chats.map((c) => c.id).join()).join('|'));

/** What a dot at the end of the row is about, or what came of the chat. */
const signOf = ({ id }: ChatSession) => (chats.isAnswering(id) ? 'Answering' : chats.known(id)?.unread ? 'Unread' : outcomes.value.get(id)?.text ?? '');
const waits = ({ id }: ChatSession) => !!outcomes.value.get(id)?.waits;

const renaming = ref('');
const spent = useChatCost(() => chats.open);
const { items, act, busy } = useChatActions();
function chosen(id: string, what: ChatAction) {
  if (what === 'rename') renaming.value = id;
  else void act(id, what);
}

const showArchive = ref(false);
const key = (chat: ChatSession) => chat.id;
const restoring = useAction(async (chat: ChatSession) => {
  await chats.setArchived(chat.id, false);
  emit('choose', chat.id);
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
  <nav class="history" aria-label="Chats">
    <header class="history__head">
      <SearchField v-model="words" class="history__find" label="Search chats" />
      <button v-if="!closed" type="button" class="btn quiet lead" aria-label="New chat" @click="emit('choose', NEW)"><AppIcon name="add" :size="14" /> New</button>
    </header>
    <LoadState :of="chats.list" failed="The chats could not be loaded." :is-empty="() => !groups.length && !archived.length">
      <div ref="list">
        <section v-for="group in groups" :key="group.label" :aria-label="group.label">
          <h2 class="eyebrow history__age">{{ group.label }}</h2>
          <ul class="list-rows">
            <li v-for="chat in group.chats" :key="chat.id" :data-chat="chat.id" class="history__row">
              <RenameField
                v-if="renaming === chat.id" :name="chats.nameOf(chat.id)" label="Chat name" failed="The chat was not renamed."
                :rename="(to) => chats.rename(chat.id, to)" @done="renaming = ''"
              />
              <template v-else>
                <button type="button" class="list-row history__chat" :aria-current="chat.id === chats.open || undefined" :title="`${chats.nameOf(chat.id)}\n${dateTime(chat.updated, now)}`" @click="emit('choose', chat.id)">
                  <span class="list-row__name">{{ chats.nameOf(chat.id) }}</span>
                  <span v-if="signOf(chat)" class="list-row__beside history__sign" :class="{ 'history__sign--waits': waits(chat) }">{{ signOf(chat) }}</span>
                  <span class="list-row__end history__when">{{ sinceDay(chat.updated, now) }}</span>
                </button>
                <span class="history__more"><AppMenu
                  :items="items(chat.id, { move: true, spent: chat.id === chats.open ? spent.text.value : '' })" :label="`More for “${chats.nameOf(chat.id)}”`" button-class="icon-btn sm"
                  :disabled="busy(chat.id)" @select="(what) => chosen(chat.id, what)"
                /></span>
              </template>
            </li>
          </ul>
        </section>
      </div>
      <template #empty>
        <p v-if="words.trim()" class="list-none">No chats match “{{ words.trim() }}”.</p>
        <EmptyPage v-else line="No chats yet" />
      </template>
    </LoadState>
    <section v-if="archived.length" class="history__archive" aria-label="Archived">
      <button type="button" class="btn quiet at-edge" :aria-expanded="showArchive" @click="showArchive = !showArchive">
        <AppIcon :name="showArchive ? 'chevron-down' : 'chevron-right'" :size="12" /> Archived <span class="count">{{ archived.length }}</span>
      </button>
      <ul v-if="showArchive" class="list-rows">
        <li v-for="chat in archived" :key="chat.id" class="list-row">
          <span class="list-row__name" :title="chats.nameOf(chat.id)">{{ chats.nameOf(chat.id) }}</span>
          <button type="button" class="list-row__end icon-btn sm" :aria-label="`Restore “${chats.nameOf(chat.id)}”`" title="Restore" :disabled="restoring.busy(chat.id)" @click="restoring.run(chat)"><AppIcon name="restore" :size="14" /></button>
          <button type="button" class="list-row__end icon-btn sm danger" :aria-label="`Delete “${chats.nameOf(chat.id)}”`" title="Delete" :disabled="deleting.busy(chat.id)" @click="remove(chat)"><AppIcon name="trash" :size="14" /></button>
        </li>
      </ul>
    </section>
  </nav>
</template>

<style scoped>
.history {
  box-sizing: border-box;
  width: 100%;
  max-width: var(--talk-width, 760px);
  margin: 0 auto;
  padding: 12px var(--talk-side, 16px) 24px;
}
.history__head {
  display: flex;
  align-items: center;
  gap: 8px;
}
/* Its icon stands on the edge of the names. */
.history__find {
  margin-left: calc(-1 * var(--row-reach));
}
.history__age {
  margin: 18px 0 4px;
}
.history__row {
  position: relative;
  display: flex;
  align-items: center;
  min-height: var(--h-control);
  padding: 0 var(--row-reach);
}
.history__chat {
  margin: 0 calc(-1 * var(--row-reach));
  width: calc(100% + 2 * var(--row-reach));
  padding-right: calc(var(--row-reach) + 32px);
  border: none;
  background: none;
  font: inherit;
}
.history__sign {
  font-size: var(--fs-sm);
}
.history__sign--waits {
  color: var(--warn-ink);
}
.history__when {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.history__more {
  position: absolute;
  right: 4px;
}
/* With a mouse the menu takes the place of the time, which the tooltip has as well. */
@media (hover: hover) {
  .history__chat {
    padding-right: var(--row-reach);
  }
  .history__when {
    min-width: 28px;
    text-align: right;
  }
  .history__row:not(:hover, :focus-within, :has([aria-expanded='true'])) > .history__more,
  .history__row:is(:hover, :focus-within, :has([aria-expanded='true'])) .history__when {
    opacity: 0;
  }
}
.history__archive {
  margin-top: 18px;
}
@media (max-width: 860px) {
  .history__chat {
    padding-right: calc(var(--row-reach) + 40px);
  }
}
</style>
