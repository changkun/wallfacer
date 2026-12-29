<script setup lang="ts">
// The parts of a task, what is done in each one now where that is not the work itself, and how
// long it has taken.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task } from '../../api/types';
import { duration, elapsed } from '../../lib/format';
import { TASK_STATUS } from '../../lib/labels';
import { taskLink } from '../../lib/links';
import { isWorking } from '../../lib/taskStatus';
import { useNow } from '../../lib/useNow';
import StateGlyph from '../../ui/StateGlyph.vue';
import { taskName } from '../dependencies';
import { doingNow } from '../now';

const props = defineProps<{ parts: Task[] }>();
const now = useNow();

const rows = computed(() => props.parts.map((part) => {
  const { glyph, label } = TASK_STATUS[part.status];
  const works = isWorking(part) ? doingNow(part) : undefined;
  return {
    id: part.id, name: taskName(part), glyph, label,
    doing: works && works.text !== label ? works.text : '',
    time: works ? elapsed(part.started_at ?? works.since, null, now.value) : part.worked_ms ? duration(part.worked_ms) : '',
  };
}));
</script>

<template>
  <ul class="parts" aria-label="Parts">
    <li v-for="p in rows" :key="p.id">
      <RouterLink class="parts__one" :to="taskLink(p.id)">
        <StateGlyph :glyph="p.glyph" :label="p.label" :size="14" />
        <span class="parts__name">{{ p.name }}</span>
        <span v-if="p.doing" class="parts__note">{{ p.doing }}</span>
        <span class="parts__note">{{ p.time }}</span>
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
.parts__one {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: max(var(--h-control), var(--touch));
  padding: 0 8px;
  border-radius: var(--r-sm);
  color: var(--ink);
  line-height: 20px;
  text-decoration: none;
}
.parts__one:hover {
  background: var(--bg-hover);
}
.parts__one > svg {
  flex: none;
}
.parts__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.parts__note {
  flex: none;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
</style>
