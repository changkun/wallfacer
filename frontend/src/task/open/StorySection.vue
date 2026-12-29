<script setup lang="ts">
// A phase of the work, or a turn: a heading with how long it took, and below it what the agent did.
// When it was and what it has cost is its tooltip.
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { cost, duration } from '../../lib/format';
import { fileLink } from '../../lib/links';
import type { Now } from '../../steps/events';
import { linesOf, type Line } from '../../steps/lines';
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

const took = computed(() => (props.section.ms && props.section.ms >= 1000 ? duration(props.section.ms) : ''));
const aside = computed(() => [props.time, props.section.cost ? cost(props.section.cost) : ''].filter(Boolean).join(' · '));

type Drawn = { key: string; lines: Line[] } | { key: string; entry: Entry };
/** The steps in lines. The name of a phase is the fold of what is below it. */
const drawn = computed((): Drawn[] => {
  if (!props.open) return [];
  let at = 0;
  return props.section.parts.map((part): Drawn => {
    if ('entry' in part) return { key: `e${part.entry.id}`, entry: part.entry };
    const lines = linesOf(part.rows, { now: props.now?.row, fold: props.section.told ? 'several' : true }).map((l) => ({ ...l, at: l.at + at }));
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
    <summary class="part__head" :title="aside" @click.prevent="emit('toggle')">
      <span class="part__title">{{ section.title }} <span v-if="section.agent" class="part__agent">{{ section.agent }}</span></span>
      <AppIcon class="part__opens" name="chevron-right" :size="12" />
      <span class="part__took">{{ took }}</span>
    </summary>
    <div v-if="open" class="part__body">
      <MarkdownText v-if="section.text" class="part__text" :text="section.text" />
      <button v-if="earlier" type="button" class="btn quiet part__earlier" @click="above(() => { portions++; })">{{ Math.min(earlier, PORTION) }} earlier</button>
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
  gap: 6px;
  min-height: max(var(--h-control), var(--touch));
  margin-inline: -8px;
  padding: 4px 8px;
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
  color: var(--ink-4);
  transition: rotate var(--dur-hover);
}
.part[open] > .part__head > .part__opens {
  rotate: 90deg;
}
.part__title {
  min-width: 0;
  font-weight: var(--fw-medium);
}
.part__agent {
  margin-left: 6px;
  font-weight: 400;
  color: var(--ink-3);
}
.part__took {
  flex: none;
  margin-left: auto;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
.part__body {
  padding: 0 0 10px;
}
/* The words of a step stand on the edge of the column, and its ground goes beyond it. */
.part__body > .steps {
  margin-inline: -6px;
}
.part__body > .steps :deep(> .is-problem) {
  margin-inline: 6px;
}
.part__text {
  padding: 2px 0 8px;
  color: var(--ink-2);
}
.part__earlier {
  display: block;
  margin: 0 auto;
}
</style>
