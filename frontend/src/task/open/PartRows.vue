<script setup lang="ts">
// Parts of a task in rows, each with its state or what is done in it now, and how long that has
// taken. The rows of a phone have the name on their first line and the rest below it.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task } from '../../api/types';
import { duration, elapsed } from '../../lib/format';
import { TASK_STATUS } from '../../lib/labels';
import { taskLink } from '../../lib/links';
import { isWorking } from '../../lib/taskStatus';
import { useNow } from '../../lib/useNow';
import { useAgentsStore } from '../../stores/agents';
import LiveWords from '../../ui/LiveWords.vue';
import StateGlyph from '../../ui/StateGlyph.vue';
import { taskName, useDependencies } from '../dependencies';
import { doingNow } from '../now';
import { standsBecause } from '../parts';

const props = defineProps<{ parts: Task[]; label: string }>();
const now = useNow();
const agents = useAgentsStore();
const waitsFor = useDependencies();

const rows = computed(() => props.parts.map((part) => {
  const doing = isWorking(part) ? doingNow(part, agents.actions.get(part.id)) : undefined;
  return {
    id: part.id, name: taskName(part), glyph: TASK_STATUS[part.status].glyph, doing,
    stands: doing ? '' : standsBecause(part, waitsFor(part)),
    time: doing ? elapsed(part.started_at ?? doing.since, null, now.value) : part.worked_ms ? duration(part.worked_ms) : '',
  };
}));
</script>

<template>
  <ul class="parts" :aria-label="label">
    <li v-for="p in rows" :key="p.id">
      <RouterLink class="parts__one" :to="taskLink(p.id)">
        <StateGlyph class="parts__mark" :glyph="p.glyph" label="" :size="14" />
        <span class="parts__name">{{ p.name }}</span>
        <LiveWords v-if="p.doing" class="parts__state" :text="p.doing.text" :title="p.doing.whole" />
        <span v-else class="parts__state">{{ p.stands }}</span>
        <span class="parts__time">{{ p.time }}</span>
      </RouterLink>
    </li>
  </ul>
</template>

<style scoped>
.parts {
  margin: 0 -8px;
  padding: 0;
  list-style: none;
}
/* Each column is as wide whatever is in it, so that a row stays as it is while its part goes on. */
.parts__one {
  display: grid;
  grid-template-columns: 14px minmax(0, 1fr) 38% 72px;
  gap: 0 8px;
  padding: calc((max(var(--h-control), var(--touch)) - 20px) / 2) 8px;
  border-radius: var(--r-sm);
  color: var(--ink);
  line-height: 20px;
  text-decoration: none;
}
.parts__one:hover {
  background: var(--bg-hover);
}
.parts__mark {
  height: 20px;
}
.parts__name,
.parts__state {
  overflow-wrap: anywhere;
}
.parts__state,
.parts__time {
  --words: var(--ink-3);
  font-size: var(--fs-sm);
}
.parts__state:not(.live-words),
.parts__time {
  color: var(--ink-3);
}
.parts__time {
  font-variant-numeric: tabular-nums;
  text-align: right;
  white-space: nowrap;
}
@media (max-width: 860px) {
  .parts__one {
    grid-template-columns: 14px minmax(0, 1fr) auto;
    padding-block: 8px;
  }
  .parts__name {
    grid-column: 2 / -1;
  }
  .parts__state {
    grid-column: 2;
  }
}
</style>
