<script setup lang="ts">
// What runs, each with the way to it: the tasks at work and the chat in which an agent answers.
// The heading says that they run, so a row has a second line only for more than that.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { useChatStore } from '../chat/chats';
import { logoOf, modelName } from '../models/models';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { workIsListed } from '../task/now';
import LogoMark from '../ui/LogoMark.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { derivePresence, type PresenceEntry } from './presence';

/** Folded, the sidebar has room for the marks alone. */
defineProps<{ folded?: boolean }>();

const config = useConfigStore();
const tasks = useTaskStore();
const chats = useChatStore();
const presence = computed(() => derivePresence({
  tasks: workIsListed.value ? [] : tasks.tasks,
  chat: chats.running ? { id: chats.running, name: chats.nameOf(chats.running) } : null,
  settings: config.server,
}));
const detail = (p: PresenceEntry) => [p.doing, p.model && modelName(config.server, p.model)].filter(Boolean).join(', ');
</script>

<template>
  <div v-if="presence.length" class="running" :class="{ 'running--folded': folded }" role="group" aria-label="Running">
    <div v-if="!folded" class="eyebrow running__title" aria-hidden="true">Running</div>
    <RouterLink
      v-for="p in presence" :key="p.id" :to="p.to" class="running__row"
      :title="[p.name, detail(p)].filter(Boolean).join('\n')" :aria-label="detail(p) ? `${p.name}. ${detail(p)}` : undefined"
      @click="p.kind === 'chat' && chats.choose(p.id)"
    >
      <StateGlyph class="running__glyph" glyph="run" label="" :size="14" />
      <template v-if="!folded">
        <span class="running__text">
          <span class="running__name">{{ p.name }}</span>
          <span v-if="p.doing" class="running__doing">{{ p.doing }}</span>
        </span>
        <LogoMark v-if="p.model" class="running__logo" :name="logoOf(config.server, p.model)" plain :size="13" />
      </template>
    </RouterLink>
  </div>
</template>

<style scoped>
.running {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: 2px;
}
.running__title {
  padding: 0 8px 5px;
}
.running__row {
  display: flex;
  flex: none;
  align-items: flex-start;
  gap: 8px;
  min-width: 0;
  padding: 4px 8px;
  border-radius: var(--r-sm);
  color: var(--ink-2);
  font-size: var(--fs-sm);
  line-height: 1.35;
  text-decoration: none;
}
.running__row:hover {
  background: var(--bg-hover);
  color: var(--ink);
}
.running__glyph {
  margin-top: 1px;
}
.running__logo {
  margin: 2px 0 0 auto;
}
.running__text {
  min-width: 0;
}
.running__name,
.running__doing {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.running__doing {
  color: var(--ink-3);
  font-size: var(--fs-10);
}
@media (max-width: 860px) {
  .running__row {
    align-items: center;
    min-height: var(--touch);
    font-size: var(--fs-base);
  }
  .running__glyph,
  .running__logo {
    margin-block: 0;
  }
}
.running--folded > .running__row {
  justify-content: center;
  padding: 8px 0;
}
</style>
