<script setup lang="ts">
// The chats of the navigation, each with the menu that it has in the list of all chats.
import { ref } from 'vue';
import { RouterLink } from 'vue-router';
import { projectLink } from '../lib/links';
import { FIRST } from '../projects/projects';
import NavRow from '../ui/NavRow.vue';
import RenameField from '../ui/RenameField.vue';
import { useChatActions, useChatCost, type ChatAction } from './chatActions';
import type { ChatRow } from './chatRows';
import { useChatStore } from './chats';

defineProps<{ rows: ChatRow[]; /** There are others. */ more: boolean; /** The page shows all of them. */ listed: boolean }>();

const chats = useChatStore();
const { items, act, busy } = useChatActions();
const spent = useChatCost(() => chats.open);
const renaming = ref('');
function chosen(id: string, what: ChatAction) {
  if (what === 'rename') renaming.value = id;
  else void act(id, what);
}
const ALL = { ...projectLink(FIRST), query: { view: 'history' } };
</script>

<template>
  <ul class="chat-rows">
    <template v-for="{ chat, name, sign, current } in rows" :key="chat.id">
      <li v-if="renaming === chat.id" class="chat-rows__name">
        <RenameField :name="name" label="Chat name" failed="The chat was not renamed." :rename="(to) => chats.rename(chat.id, to)" @done="renaming = ''" />
      </li>
      <NavRow
        v-else :name="name" :to="projectLink(FIRST, chat.id)" :current="current" :sign="sign" :busy="busy(chat.id)"
        :items="items(chat.id, { move: true, spent: chat.id === chats.open ? spent.text.value : '' })" @select="(what) => chosen(chat.id, what)"
      />
    </template>
    <li v-if="more"><RouterLink :to="ALL" class="nav-btn chat-rows__all" :class="{ active: listed }" :aria-current="listed ? 'page' : undefined"><span class="nav-label">All chats</span></RouterLink></li>
  </ul>
</template>

<style scoped>
.chat-rows {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
/* What is written stands where the name does. */
.chat-rows__name {
  display: flex;
  align-items: center;
  min-height: var(--h-control);
  padding: 0 1px;
}
/* It is no chat, and has no mark that says so. */
.chat-rows__all:not(:hover, .active) {
  color: var(--ink-3);
}
</style>
