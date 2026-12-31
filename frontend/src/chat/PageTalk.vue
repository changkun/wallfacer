<script setup lang="ts">
// The conversation that fills a page or a pane of it, or the list of the other chats.
import { ref } from 'vue';
import BeforeChat from '../projects/BeforeChat.vue';
import ChatHistory from './ChatHistory.vue';
import { useChatStore } from './chats';
import ConversationView from './ConversationView.vue';

defineProps<{
  /** Whose chats they are. */
  project: string;
  /** The list is there. */
  history: boolean;
  visible: boolean;
  /** No chat can begin here. */
  closed?: boolean;
}>();
const emit = defineEmits<{ choose: [chat: string]; note: [] }>();

const chats = useChatStore();
const talk = ref<InstanceType<typeof ConversationView> | null>(null);
defineExpose({ focus: () => talk.value?.focus() });
</script>

<template>
  <section class="page-talk" aria-label="Chat">
    <div v-if="history" class="page-talk__history"><ChatHistory :closed="closed" @choose="emit('choose', $event)" /></div>
    <slot>
      <ConversationView v-show="!history" ref="talk" :chat="chats.open" :visible="visible && !history" start="What should we work on?">
        <template #new><BeforeChat :project="project" @note="emit('note')" /></template>
      </ConversationView>
    </slot>
  </section>
</template>

<style scoped>
.page-talk {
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
.page-talk__history {
  flex: 1;
  min-height: 0;
  padding: var(--talk-top) 0 var(--foot-room, 0px);
  overflow: hidden auto;
  overscroll-behavior-y: contain;
}
@media (max-width: 860px) {
  .page-talk {
    --talk-side: 16px;
    --talk-ground: var(--bg); /* that of the whole page, beneath what floats over it */
    --cover: var(--bg);
    background: var(--bg);
  }
}
</style>
