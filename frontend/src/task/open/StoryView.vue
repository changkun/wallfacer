<script setup lang="ts">
// The story of a task: its headings, which fold the steps below them, and between them what was
// written, answered and what has happened.
import { computed, ref, watch } from 'vue';
import type { Task } from '../../api/types';
import AgentText from '../../files/AgentText.vue';
import { date, dateTime, instant, time } from '../../lib/format';
import { useNow } from '../../lib/useNow';
import type { Now } from '../../steps/events';
import { isWorking } from '../../lib/taskStatus';
import type { Item } from './story';
import StoryLine from './StoryLine.vue';
import StorySection from './StorySection.vue';

const props = defineProps<{
  task: Task;
  story: Item[];
  /** What the agent is at, while it works. */
  now?: Now;
  above?: (more: () => void) => void;
}>();
/** Whether every heading is open, for all of them at once. */
const all = defineModel<boolean | undefined>('all');

const clock = useNow();
const folders = computed(() => Object.values(props.task.worktree_paths ?? {}));
const sections = computed(() => props.story.filter((s) => s.kind === 'section'));
/** The part of the work with the step that goes on. */
const present = computed(() => sections.value.find((s) => s.parts.some((p) => 'rows' in p && !!props.now?.row && p.rows.includes(props.now.row))) ?? sections.value.at(-1));

const pressed = ref(new Map<string, boolean>());
watch(all, () => { pressed.value = new Map(); });
// What was done while the person looked on stays open when the summary has a name for it, and so
// does what was on the screen before there was a summary.
const watched = ref(isWorking(props.task) ? Date.now() : Infinity);
watch(() => sections.value.some((s) => s.told), (told) => { if (told) watched.value = 0; });
const isOpen = (s: (typeof sections.value)[number]) => pressed.value.get(s.key) ?? all.value
  ?? (!s.told || s.until >= watched.value || (isWorking(props.task) && s === sections.value.at(-1)));
const toggle = (s: (typeof sections.value)[number]) => { pressed.value.set(s.key, !isOpen(s)); };

const atOf = (item: Item) => (item.kind === 'section' ? item.at : item.kind === 'entry' ? instant(item.entry.at) : NaN);
/** The time of each entry, with the day where it is another one than before. */
const times = computed(() => {
  let day = date(clock.value, clock.value);
  return props.story.map((item) => {
    const at = atOf(item);
    if (!at) return '';
    const before = day;
    day = date(at, clock.value);
    return day === before ? time(at) : dateTime(at, clock.value);
  });
});
</script>

<template>
  <p v-if="!story.length && !now" class="story__none">No activity yet.</p>
  <ol v-else class="story">
    <li v-for="(item, i) in story" :key="item.key">
      <StorySection
        v-if="item.kind === 'section'" :of="task.id" :section="item" :open="isOpen(item)" :time="times[i]" :folders="folders"
        :now="item === present ? now : undefined" :above="above ?? ((more) => more())" @toggle="toggle(item)"
      />
      <StoryLine v-else-if="item.kind === 'entry'" :of="task.id" :entry="item.entry" :time="times[i]" />
      <div v-else class="story__answer">
        <AgentText :text="item.text" />
        <p v-if="item.cut" class="story__cut">The answer is incomplete.</p>
      </div>
    </li>
  </ol>
</template>

<style scoped>
.story {
  margin: 0;
  padding: 0;
  list-style: none;
}
.story__none {
  margin: 0;
  color: var(--ink-3);
}
.story__answer {
  padding: 8px 0 14px;
}
.story__answer :deep(.markdown-text) {
  font-size: var(--fs-base);
  line-height: 1.6;
}
.story__cut {
  margin: 4px 0 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
