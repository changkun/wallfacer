<script setup lang="ts">
// The chat on the start page of Plan, where there are no specs yet. It begins
// with a new chat; the others are under its name.
import { useChatStore } from './chats';
import ChatTitle from './ChatTitle.vue';
import ConversationView from './ConversationView.vue';

const chats = useChatStore();
</script>

<template>
  <section class="plan-chat" aria-label="Chat">
    <header class="plan-chat__head"><ChatTitle :chat="chats.planning" switcher @choose="(id) => { chats.planning = id; }" /></header>
    <ConversationView :chat="chats.planning" start="What should we plan?" />
  </section>
</template>

<style scoped>
.plan-chat {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  height: 100%;
}
.plan-chat__head {
  display: flex;
  flex: none;
  align-items: center;
  box-sizing: border-box;
  width: 100%;
  max-width: 760px;
  min-height: 44px;
  margin: 0 auto;
  padding: 0 16px;
}
</style>
