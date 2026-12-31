<script setup lang="ts">
// What runs, each with the way to it.
// The heading says that they run, so a row has a second line only for more than that.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { useChatStore } from '../chat/chats';
import { logoOf, modelName } from '../models/models';
import { useAgentsStore } from '../stores/agents';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { workIsListed } from '../task/now';
import LiveWords from '../ui/LiveWords.vue';
import LogoMark from '../ui/LogoMark.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { derivePresence, type PresenceEntry } from './presence';

/** Folded, the sidebar has room for the marks alone. */
defineProps<{ folded?: boolean }>();

const config = useConfigStore();
const tasks = useTaskStore();
const chats = useChatStore();
const agents = useAgentsStore();
const presence = computed(() => derivePresence({
  tasks: tasks.tasks,
  listed: workIsListed.value,
  agents: agents.all,
  chat: (id) => ({ name: chats.nameOf(id), project: chats.find(id)?.project ?? '' }),
  settings: config.server,
}));
const detail = (p: PresenceEntry) => [p.doing, p.model && modelName(config.server, p.model)].filter(Boolean).join(', ');
</script>

<template>
  <div v-if="presence.length" class="running" :class="{ 'running--folded': folded }" role="group" aria-label="Running">
    <div class="eyebrow running__title" aria-hidden="true">Running</div>
    <RouterLink
      v-for="p in presence" :key="p.id" :to="p.to" class="running__row"
      :title="[p.name, detail(p)].filter(Boolean).join('\n')" :aria-label="detail(p) ? `${p.name}. ${detail(p)}` : undefined"
    >
      <StateGlyph class="running__glyph" glyph="run" label="" />
      <span class="running__text">
        <span class="running__name">{{ p.name }}</span>
        <LiveWords v-if="p.doing" class="running__doing" :text="p.doing" :end="p.end" />
      </span>
      <LogoMark v-if="p.model && !folded" class="running__logo" :name="logoOf(config.server, p.model)" plain :size="14" />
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
  padding: 0 var(--row-reach) 4px;
}
.running__row {
  display: flex;
  flex: none;
  align-items: flex-start;
  gap: var(--gap-inline);
  min-width: 0;
  min-height: var(--h-control);
  padding: 6px var(--row-reach);
  border-radius: var(--r-sm);
  color: var(--ink-2);
  line-height: 20px;
  text-decoration: none;
}
.running__row:hover {
  background: var(--bg-hover);
  color: var(--ink);
}
/* In the line of the marks of the pages, on the middle of the first line. */
.running__glyph {
  margin: 2px 1px;
}
.running__logo {
  margin: 3px 0 0 auto;
}
/* Two lines from the beginning: what an agent does is known a moment after it has begun. Until then
   the name is in the middle, with its marks. */
.running__text {
  display: flex;
  flex-direction: column;
  justify-content: center;
  min-width: 0;
  min-height: 40px;
}
.running__row:not(:has(.running__doing)) {
  align-items: center;
}
.running__row:not(:has(.running__doing)) .running__logo {
  margin-block: 0;
}
.running__name {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.running__doing {
  --words: var(--ink-3);
  font-size: var(--fs-sm);
}
@media (max-width: 860px) {
  .running__row {
    align-items: center;
  }
  .running__glyph,
  .running__logo {
    margin-block: 0;
  }
}
/* The words keep their lines, so that the marks stay where they are. */
.running--folded > .running__title,
.running--folded .running__text {
  visibility: hidden;
}
.running--folded .running__text {
  width: 0;
}
</style>
