<script setup lang="ts">
// What every card of a board is made of, one of the person, of their team or of a routine, and
// the same in one line of a list: the title, which is a link and covers all of it, so a press
// anywhere opens the card; how it stands; and what else is known about it, with how long it has
// waited and the next step at the end. What else can be pressed lies above the link. On a phone the
// step comes first, where the round button at the foot never lies over it.
import { computed } from 'vue';
import { RouterLink, type RouteLocationRaw } from 'vue-router';
import type { TaskStatus } from '../api/types';
import { TASK_STATUS } from '../lib/labels';
import { isOver } from '../lib/taskStatus';
import type { Note } from '../task/notes';
import TaskNotes from '../task/TaskNotes.vue';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import StateGlyph from '../ui/StateGlyph.vue';
import { saidByColumn } from './columns';

const props = defineProps<{
  to: RouteLocationRaw;
  name: string;
  status: TaskStatus;
  /** Takes the place of the mark of the state, for what has none. */
  icon?: IconName;
  /** One line of a list, and not a card. */
  row?: boolean;
  /** It stands under the head of its state, which it need not repeat. */
  inColumn?: boolean;
  /** The notes take more lines than one where they need them. */
  wraps?: boolean;
  /** What is done now. */
  live?: string;
  notes: Note[];
  /** Since when it is so, for the tooltip. */
  dated: string;
  /** For how long somebody has waited for the person. */
  waited?: string;
}>();

const state = computed(() => TASK_STATUS[props.status]);
const over = computed(() => isOver(props));
/** Where tasks of every state are listed, the marks stand under each other before the titles. */
const leads = computed(() => props.row && !props.inColumn);
const marked = computed(() => !leads.value && (!!props.icon || !props.inColumn || !saidByColumn(props.status)));
/** One mark is enough for the line. */
const notes = computed(() => (marked.value && !props.live ? props.notes.map((n, i) => (i ? n : { ...n, tone: 'neutral' as const })) : props.notes));
</script>

<template>
  <article class="task-card" :class="[`task-card--${state.glyph}`, { 'task-card--row': row, 'task-card--wraps': wraps, 'task-card--over': over }]">
    <template v-if="leads">
      <AppIcon v-if="icon" class="task-card__lead" :name="icon" :size="16" />
      <StateGlyph v-else class="task-card__lead" :glyph="state.glyph" :label="state.label" />
    </template>
    <h3 class="task-card__title"><RouterLink class="task-card__link" :to="to" :title="`${name}\n${dated}`" draggable="false" data-card-link><slot>{{ name }}</slot></RouterLink></h3>
    <span v-if="$slots.corner || row" class="task-card__corner"><slot name="corner" /></span>

    <div v-if="marked || live || notes.length || $slots.notes" class="task-card__state">
      <template v-if="marked">
        <AppIcon v-if="icon" class="task-card__mark" :name="icon" :size="13" />
        <StateGlyph v-else class="task-card__mark" :glyph="state.glyph" :label="state.label" :size="12" />
      </template>
      <span v-if="live" class="task-card__live">{{ live }}</span>
      <TaskNotes v-if="notes.length || $slots.notes" class="task-card__notes" :notes="notes"><slot name="notes" /></TaskNotes>
      <span v-else-if="!live && !icon" aria-hidden="true">{{ state.label }}</span>
    </div>
    <slot name="text" />

    <div class="task-card__foot">
      <div class="task-card__facts"><slot name="facts" /></div>
      <div class="task-card__end">
        <span class="task-card__size"><slot name="size" /></span>
        <span v-if="waited || row" class="task-card__waited" :title="waited && `Waiting for ${waited}`">{{ waited }}</span>
        <span class="task-card__steps"><slot name="steps" /></span>
      </div>
    </div>
  </article>
</template>

<style scoped>
.task-card {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 9px 12px 8px;
  background: var(--bg-card);
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  transition:
    box-shadow var(--dur-hover),
    border-color var(--dur-hover);
  /* A long column is laid out only where it is seen. */
  content-visibility: auto;
  contain-intrinsic-size: auto 92px;
}
.task-card--over {
  background: transparent;
}
/* A finger leaves the look of a mouse behind it. */
@media (hover: hover) {
  .task-card:hover {
    border-color: var(--ink-4);
  }
}
.task-card:has(.task-card__link:focus-visible) {
  outline: 2px solid var(--focus-ring);
  outline-offset: 1px;
}
.task-card--fresh {
  animation: ring 1.2s ease-out;
}
.task-card__title {
  margin: 0;
  padding-right: 48px; /* the corner */
  font-size: var(--fs-md);
  font-weight: var(--fw-medium);
  line-height: 1.35;
}
.task-card__link {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  overflow-wrap: anywhere;
  color: var(--ink);
  text-decoration: none;
  outline: none;
}
.task-card__link::after {
  content: "";
  position: absolute;
  inset: 0;
  border-radius: inherit;
  cursor: pointer;
}
.task-card--over .task-card__link {
  color: var(--ink-2);
}
.task-card__corner {
  position: absolute;
  z-index: 1; /* above the link */
  top: 7px;
  right: 6px;
  display: flex;
  align-items: center;
  gap: 4px;
  height: 24px;
}
.task-card__state {
  display: flex;
  align-items: flex-start;
  gap: 5px;
  font-size: var(--fs-sm);
  line-height: 1.4;
  color: var(--ink-2);
}
/* One line, whose height is the same whatever it says: the time grows, and a note comes and goes. */
.task-card:not(.task-card--wraps) :is(.task-card__state, .task-card__notes) {
  flex-wrap: nowrap;
  min-width: 0;
}
.task-card:not(.task-card--wraps) .task-card__notes {
  flex: 1 1 0;
}
.task-card:not(.task-card--wraps) .task-card__notes :deep(.note__text) {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.task-card__mark {
  flex: none;
  margin-top: 0.22em;
}
.task-card__live {
  flex: 0 1 auto;
  min-width: 0;
  margin-right: 7px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
/* The change, the time and the next step go to a second line together when there is no room. A card
   without any of them ends before. */
.task-card:not(.task-card--row) .task-card__foot:not(:has(.task-card__facts > *, .task-card__size > *, .task-card__steps > *, .task-card__waited)) {
  display: none;
}
.task-card__foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px 10px;
  min-height: 24px;
  font-size: var(--fs-10);
  line-height: 1.4;
  color: var(--ink-3);
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
.task-card__facts {
  flex: 0 1 auto;
  display: flex;
  flex-wrap: wrap;
  gap: 4px 10px;
  min-width: 0;
}
.task-card__end {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 10px;
}
.task-card__facts:empty,
.task-card__size:empty {
  display: none;
}
.task-card__steps {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  margin-left: auto;
}

/* ---- one line of a list, whose parts have the same place in each ---- */
.task-card--row {
  flex-direction: row;
  align-items: center;
  gap: 10px;
  min-height: 40px;
  padding: 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  contain-intrinsic-size: auto 40px;
}
@media (hover: hover) {
  .task-card--row:hover {
    background: var(--bg-hover);
  }
}
.task-card--row:has(.task-card__link:focus-visible) {
  outline-offset: -2px;
}
.task-card__lead {
  flex: none;
}
.task-card--row .task-card__title {
  flex: 0 1 auto;
  min-width: 96px;
  padding: 0;
}
.task-card--row .task-card__link {
  -webkit-line-clamp: 1;
}
.task-card--row .task-card__state {
  flex: 0 100 auto;
  min-width: 0;
  height: 1.4em;
  overflow: hidden;
  color: var(--ink-3);
}
.task-card.task-card--row .task-card__notes {
  flex: 0 1 auto;
  color: inherit;
}
.task-card--row .task-card__foot {
  flex: 1 0 auto;
  flex-wrap: nowrap;
  justify-content: flex-end;
}
.task-card--row .task-card__facts {
  flex-wrap: nowrap;
}
.task-card--row .task-card__end {
  flex: none;
}
.task-card--row .task-card__size {
  display: inline-flex;
  justify-content: flex-end;
  width: 92px;
}
.task-card--row .task-card__waited {
  width: 56px;
  text-align: right;
}
.task-card--row .task-card__steps {
  justify-content: flex-end;
  width: var(--steps, 72px);
  margin-left: 0;
}
.task-card--row .task-card__corner {
  position: relative;
  inset: auto;
  order: 1;
  justify-content: flex-end;
  min-width: 44px;
}
@media (max-width: 768px) {
  /* Under the thumb of the left hand as well, and never below the round button. */
  .task-card :is(.task-card__steps, .task-card__end) {
    margin-left: 0;
  }
  .task-card :is(.task-card__facts, .task-card__end) {
    display: contents;
  }
  .task-card__steps:not(:empty) {
    order: -1;
  }
  .task-card__waited {
    margin-left: auto;
  }
  .task-card:not(.task-card--row) .task-card__title {
    padding-right: 24px; /* no menu in the corner */
  }
  .task-card--row {
    min-height: 44px;
    padding: 0;
    border-bottom: 1px solid var(--rule);
    border-radius: 0;
  }
  .task-card--row .task-card__foot {
    display: contents;
  }
  .task-card--row .task-card__title {
    flex: 1 1 0;
    font-weight: inherit;
  }
  .task-card--row .task-card__state {
    flex: 0 0 auto;
    max-width: 45%;
  }
  /* A line has its title, why the task does not start or where its changes are, and its step. */
  .task-card--row .task-card__facts > :slotted(:not(.task-card__landed)),
  .task-card--row :is(.task-card__waited, .task-card__size, .task-card__corner):empty,
  .task-card--row .task-card__steps:not(:has(> .task-card__step--icon)) {
    display: none;
  }
  .task-card--row :is(.task-card__size, .task-card__steps) {
    width: auto;
  }
}
</style>
