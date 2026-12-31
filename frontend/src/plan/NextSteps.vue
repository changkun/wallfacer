<script setup lang="ts">
// What the plan shows while no spec is open: the specs that a person can go on with, each with the
// step itself. A row opens its spec. Tasks are on the board, so those that wait are one row to it.
import { computed, ref } from 'vue';
import { useChatWindowStore } from '../chat/chatWindow';
import { NEW_SPEC } from '../chat/commands';
import { BOARD, projectLink } from '../lib/links';
import { NARROW, PHONE, useMedia } from '../lib/useSize';
import { useProjectsStore } from '../projects/projects';
import { useSpecStore, type Spec } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { useWorkNow } from '../task/now';
import AppIcon from '../ui/AppIcon.vue';
import { usePageHeading } from '../ui/bar';
import StateGlyph from '../ui/StateGlyph.vue';
import { urgency } from './next';
import { nameOf, statusOf } from './specStatus';
import { useSpecSteps } from './steps';
import { isArchived } from './tree';
import { useSpecLink } from './useSpecLink';

const props = defineProps<{ withoutSpecs: boolean }>();

const FEW = 6;
const chat = useChatWindowStore();
const projects = useProjectsStore();
const specs = useSpecStore();
const tasks = useTaskStore();
const work = useWorkNow();
const link = useSpecLink();
const { actions, steps, nextOf } = useSpecSteps();
const phone = useMedia(PHONE);
const onePane = useMedia(NARROW);

const rows = computed(() => specs.tree.filter((spec) => projects.shows(spec.project) && !isArchived(spec)).flatMap((spec: Spec) => {
  const next = nextOf(spec);
  const rank = urgency(spec, next);
  return rank === undefined ? [] : [{ spec, rank, step: steps[next!.step!] }];
}).sort((a, b) => a.rank - b.rank));
const all = ref(false);
const waiting = computed(() => work.needs.value.filter((task) => projects.shows(task.project)).length);

/** With nothing to go on with, a workspace without specs has only how to begin. */
const headed = computed(() => !props.withoutSpecs || waiting.value > 0);
usePageHeading(() => headed.value && onePane.value);
</script>

<template>
  <main class="next even-steps" aria-label="Next steps">
    <component :is="onePane ? 'h1' : 'h2'" v-if="headed">Next steps</component>
    <ul v-if="rows.length">
      <li v-for="{ spec, step } in all ? rows : rows.slice(0, FEW)" :key="`${spec.workspace}\n${spec.path}`" class="next__row">
        <StateGlyph :glyph="statusOf(spec).glyph" :share="statusOf(spec).share" :label="statusOf(spec).label" />
        <RouterLink class="next__name" :to="link(spec.path, spec.workspace)" :title="nameOf(spec)">{{ nameOf(spec) }}</RouterLink>
        <button type="button" class="btn quiet lead next__step" :title="step.hint" :aria-label="t('{0} “{1}”', step.label, nameOf(spec))" :disabled="actions.busy()" @click="step.run(spec)">{{ step.label }}</button>
      </li>
    </ul>
    <button v-if="rows.length > FEW && !all" type="button" class="btn quiet at-edge" @click="all = true">More</button>
    <div v-if="waiting" class="next__row next__board">
      <StateGlyph glyph="wait" label="" />
      <RouterLink class="next__name" :to="BOARD">{{ tn(waiting, '{0} waiting task', '{0} waiting tasks') }}</RouterLink>
      <AppIcon name="chevron-right" :size="14" />
    </div>
    <p v-if="!rows.length && !waiting && !withoutSpecs && tasks.loaded" class="next__none">Nothing to do. <RouterLink class="link" :to="projectLink(projects.shown?.id ?? projects.last())">Open chat</RouterLink></p>
    <div v-if="withoutSpecs" class="next__first">
      <p>A spec describes a feature for agents to build.</p>
      <button v-if="!phone" type="button" class="btn" aria-label="New spec" @click="chat.begin({ text: NEW_SPEC })">New</button>
    </div>
  </main>
</template>

<style scoped>
.next {
  box-sizing: border-box;
  max-width: 816px;
  margin: 0 auto;
  padding: 24px 28px 40px;
}
h1,
h2 {
  margin: 0 0 2px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  line-height: var(--h-control);
}
ul {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.next__row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: var(--h-control);
  margin: 0 -10px;
  padding: 0 10px;
  border-radius: var(--r-sm);
}
.next__row:hover {
  background: var(--bg-hover);
}
.next__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  color: var(--ink);
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* The row is one press on what it names. */
.next__name::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: var(--r-sm);
}
.next__name:focus-visible {
  outline: none;
}
.next__name:focus-visible::after {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
.next__step {
  position: relative;
}
.next__board {
  margin-top: 2px;
}
.next__board svg:last-child {
  color: var(--ink-3);
}
.next__first {
  max-width: 56ch;
  margin-top: 16px;
}
.next__first > p {
  margin: 0 0 12px;
  line-height: 1.5;
  color: var(--ink-2);
}
.next__none {
  margin: 12px 0 0;
  color: var(--ink-3);
}
@media (max-width: 900px) {
  .next {
    padding: 14px 18px 24px;
  }
  h1 {
    margin-bottom: 8px;
    font-size: var(--fs-2xl);
    font-weight: var(--fw-strong);
    letter-spacing: var(--ls-title);
    line-height: 1.25;
  }
}
</style>
