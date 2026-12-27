<script setup lang="ts">
// Leads to the task or the chat that a comment is with.
import { RouterLink } from 'vue-router';
import type { CommentReceiver } from '../api/types.gen';
import { useChatStore } from '../chat/chats';
import { useChatWindowStore } from '../chat/chatWindow';
import { taskLink } from '../lib/links';

const props = defineProps<{ to: CommentReceiver }>();
const chats = useChatStore();
const chatWindow = useChatWindowStore();
function openChat() {
  chats.choose(props.to.id);
  chatWindow.show();
}
</script>

<template>
  <RouterLink v-if="to.kind === 'task'" class="link" :to="taskLink(to.id)" :title="to.name"><slot /></RouterLink>
  <button v-else type="button" class="link" :title="to.name" @click="openChat"><slot /></button>
</template>
