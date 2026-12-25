<script setup lang="ts">
// The plan of a workspace without specs: what they are for, and the chat that
// writes the first one.
import AgentChatPanel from '../chat/AgentChatPanel.vue';
</script>

<template>
  <main class="start">
    <header>
      <h1>Turn an idea into tasks</h1>
      <p>A spec says what should happen and how to tell that it is done, before an agent changes code.</p>
      <p>Describe your idea in the chat, or type <code>/create</code> and a title to start a spec. When it is right, validate it and dispatch it to the board.</p>
    </header>
    <AgentChatPanel visible class="start__chat" />
  </main>
</template>

<style scoped>
.start {
  display: flex;
  flex: 1;
  flex-direction: column;
  box-sizing: border-box;
  min-height: 0;
  width: 100%;
  max-width: 760px;
  margin: 0 auto;
}
header {
  padding: 24px 24px 16px;
}
h1 {
  margin: 0 0 8px;
  font-size: var(--fs-2xl);
  font-weight: 600;
  letter-spacing: -0.01em;
}
p {
  margin: 6px 0 0;
  line-height: 1.5;
  color: var(--ink-2);
}
code {
  font-family: var(--font-mono);
  font-size: 12px;
}
.start__chat.start__chat {
  flex: 1;
  width: 100%;
  max-width: none;
  min-height: 0;
  border-left: none;
}
</style>
