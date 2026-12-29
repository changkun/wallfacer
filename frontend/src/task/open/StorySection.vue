<script setup lang="ts">
// A phase of the work, or a turn: a heading with when it was, how long it took and what it cost,
// and below it what the agent did.
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { cost, duration, plural } from '../../lib/format';
import { fileLink } from '../../lib/links';
import type { Now } from '../../steps/events';
import { linesOf, onlySteps, type Line } from '../../steps/lines';
import StepList from '../../steps/StepList.vue';
import AppIcon from '../../ui/AppIcon.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import type { Entry } from './events';
import type { Section } from './story';
import StoryLine from './StoryLine.vue';

const props = defineProps<{
  of: string;
  section: Section;
  open: boolean;
  time: string;
  /** What the agent is at, where it is in this part of the work. It has a line of its own. */
  now?: Now;
  folders: string[];
  /** Draws more above what is on the screen, which stays there. */
  above: (more: () => void) => void;
}>();
const emit = defineEmits<{ toggle: [] }>();
const router = useRouter();

type Drawn = { key: string; lines: Line[] } | { key: string; entry: Entry };
/** The steps in lines. Below the name of a phase that has nothing else they need no second fold. */
const drawn = computed((): Drawn[] => {
  if (!props.open) return [];
  let at = 0;
  return props.section.parts.map((part): Drawn => {
    if ('entry' in part) return { key: `e${part.entry.id}`, entry: part.entry };
    const lines = linesOf(part.rows, { now: props.now?.row, fold: !(props.section.told && onlySteps(part.rows)) }).map((l) => ({ ...l, at: l.at + at }));
    at += part.rows.length;
    return { key: `s${at}`, lines };
  });
});

/** How many lines are drawn, and how many more with each press. */
const PORTION = 200;
const portions = ref(1);
const all = computed(() => drawn.value.reduce((n, d) => n + ('lines' in d ? d.lines.length : 1), 0));
const earlier = computed(() => Math.max(0, all.value - portions.value * PORTION));
const shown = computed(() => {
  let left = portions.value * PORTION;
  const last: Drawn[] = [];
  for (const d of [...drawn.value].reverse()) {
    if (left <= 0) break;
    last.unshift('lines' in d ? { ...d, lines: d.lines.slice(-left) } : d);
    left -= 'lines' in d ? d.lines.length : 1;
  }
  return last;
});
</script>

<template>
  <details class="part" :open="open">
    <summary class="part__head" @click.prevent="emit('toggle')">
      <AppIcon class="part__opens" name="chevron-right" :size="12" />
      <span class="part__title">{{ section.title }} <span v-if="section.agent" class="part__agent">{{ section.agent }}</span></span>
      <span class="part__facts">
        <span class="part__cost">{{ section.cost ? cost(section.cost) : '' }}</span>
        <span class="part__took">{{ section.ms && section.ms >= 1000 ? duration(section.ms) : '' }}</span>
        <time>{{ time }}</time>
      </span>
    </summary>
    <div v-if="open" class="part__body">
      <MarkdownText v-if="section.text" class="part__text" :text="section.text" />
      <button v-if="earlier" type="button" class="btn quiet part__earlier" @click="above(() => { portions++; })">Show {{ plural(Math.min(earlier, PORTION), 'earlier step') }}</button>
      <template v-for="d in shown" :key="d.key">
        <StepList v-if="'lines' in d" :lines="d.lines" :folders="folders" @open="router.push(fileLink($event.path))" />
        <StoryLine v-else :of="of" :entry="d.entry" time="" />
      </template>
    </div>
  </details>
</template>

<style scoped>
.part__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 34px;
  padding: 4px 6px;
  border-radius: var(--r-sm);
  list-style: none;
  cursor: pointer;
}
.part__head::-webkit-details-marker {
  display: none;
}
.part__head:hover {
  background: var(--bg-hover);
}
.part__opens {
  flex: none;
  color: var(--ink-3);
  transition: rotate var(--dur-hover);
}
.part[open] > .part__head > .part__opens {
  rotate: 90deg;
}
.part__title {
  flex: 1;
  min-width: 0;
  font-weight: var(--fw-medium);
}
.part__agent {
  margin-left: 6px;
  font-weight: 400;
  color: var(--ink-3);
}
/* The numbers of all headings stand below each other. */
.part__facts {
  display: flex;
  flex: none;
  gap: 8px;
  text-align: right;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
.part__cost {
  min-width: 44px;
}
.part__took {
  min-width: 52px;
}
.part__facts > time {
  min-width: 58px;
}
.part__body {
  padding: 0 0 10px 20px;
}
.part__text {
  padding: 2px 6px 8px;
  color: var(--ink-2);
}
.part__earlier {
  display: block;
  margin: 0 auto;
}
@media (max-width: 480px) {
  .part__body {
    padding-left: 0;
  }
}
</style>
