<script setup lang="ts">
// What every card of a board is made of, one of the person, of their team or of a routine, and
// the same in one line of a list: the title, which is a link and covers all of it, so a press
// anywhere opens the card; how it stands; and what else is known about it, with how long it has
// waited and the next step at the end. What else can be pressed lies above the link. On a phone a
// line has the shape of every list of work there, and a card its steps on a line of their own at the
// left, where the round button at the foot never lies over them.
import { computed } from 'vue';
import { RouterLink, type RouteLocationRaw } from 'vue-router';
import type { TaskStatus } from '../api/types';
import { MERGED, TASK_STATUS, type Glyph } from '../lib/labels';
import { isOver } from '../lib/taskStatus';
import { useMedia } from '../lib/useSize';
import type { Note } from '../task/notes';
import type { Doing } from '../task/now';
import { useIsOpenHere } from '../task/open/place';
import TaskNotes from '../task/TaskNotes.vue';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import ListLine from '../ui/ListLine.vue';
import LiveWords from '../ui/LiveWords.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { saidByColumn } from './columns';
import { ONE_COLUMN } from './folding';

const props = defineProps<{
  to: RouteLocationRaw;
  name: string;
  status: TaskStatus;
  /** It is done, and its work is on its branch. */
  merged?: boolean;
  /** Takes the place of the mark of the state, for what has none. */
  icon?: IconName;
  /** The mark of that in a list of work on a phone. */
  sign?: { glyph: Glyph; label?: string };
  /** One line of a list, and not a card. */
  row?: boolean;
  /** It stands under the head of its state, which it need not repeat. */
  inColumn?: boolean;
  /** The notes take more lines than one where they need them. */
  wraps?: boolean;
  /** What is done now, and for how long. */
  live?: Doing & { lasts: string };
  notes: Note[];
  /** Since when it is so, for the tooltip. */
  dated: string;
  /** For how long somebody has waited for the person. */
  waited?: string;
  /** What else a line on a phone says, where nothing but the line is pressed. */
  words?: string[];
}>();

const isOpen = useIsOpenHere(() => props.to);
const state = computed(() => (props.merged ? MERGED : TASK_STATUS[props.status]));
/** The link lies over the whole card, so it has the tooltip of all of it. */
const title = computed(() => [props.name, props.live?.whole ?? props.live?.text, props.live?.title, props.dated].filter(Boolean).join('\n'));
const over = computed(() => isOver(props));
/** Where tasks of every state are listed, the marks stand under each other before the titles. */
const leads = computed(() => props.row && !props.inColumn);
const marked = computed(() => !leads.value && (!!props.icon || !props.inColumn || !saidByColumn(props.status)));
/** One mark is enough for the line. */
const notes = computed(() => (marked.value && !props.live ? props.notes.map((n, i) => (i ? n : { ...n, tone: 'neutral' as const })) : props.notes));
/** What is done now has the line below the title for itself on a card, and the notes are with what else is known. */
const below = computed(() => !!props.live && !props.row);

const onPhone = useMedia(ONE_COLUMN);
/** In a list of work on a phone. */
const line = computed(() => {
  if (!props.row || !onPhone.value) return null;
  const [first] = props.notes;
  const said = [props.live?.lasts, ...props.notes.map((n) => n.text), !props.live && !first && !props.icon && !saidByColumn(props.status) && state.value.label, ...props.words ?? []].filter(Boolean);
  // The color is that of the note, and not of what else is said.
  return { doing: props.live?.text, beside: said.join(' · '), tone: said.length > 1 ? undefined : first?.tone, sign: props.sign ?? (props.status === 'backlog' ? { glyph: state.value.glyph } : state.value) };
});
</script>

<template>
  <ListLine
    v-if="line" class="task-line" tag="article" :name="name" :to="to" :glyph="line.sign.glyph" :state="line.sign.label" :title="title" :doing="line.doing" :beside="line.beside" :tone="line.tone"
    :link="{ 'aria-current': isOpen || undefined, 'data-card-link': '', draggable: false }"
  ><slot>{{ name }}</slot></ListLine>
  <article v-else class="task-card" :class="[`task-card--${TASK_STATUS[status].glyph}`, { 'task-card--row': row, 'task-card--wraps': wraps, 'task-card--over': over, 'task-card--open': isOpen }]">
    <template v-if="leads">
      <AppIcon v-if="icon" class="task-card__lead" :name="icon" :size="16" />
      <StateGlyph v-else class="task-card__lead" :glyph="state.glyph" :label="state.label" />
    </template>
    <h3 class="task-card__title"><RouterLink class="task-card__link" :to="to" :title="title" :aria-current="isOpen || undefined" draggable="false" data-card-link><slot>{{ name }}</slot></RouterLink></h3>
    <span v-if="$slots.corner || row" class="task-card__corner"><slot name="corner" /></span>

    <div v-if="marked || live || notes.length || $slots.notes" class="task-card__state">
      <template v-if="marked">
        <AppIcon v-if="icon" class="task-card__mark" :name="icon" :size="13" />
        <StateGlyph v-else class="task-card__mark" :glyph="state.glyph" :label="state.label" :size="12" />
      </template>
      <span v-if="live" class="task-card__live"><LiveWords :text="live.text" /><span class="task-card__lasts">{{ ` · ${live.lasts}` }}</span></span>
      <TaskNotes v-if="!below && (notes.length || $slots.notes)" class="task-card__notes" :notes="notes"><slot name="notes" /></TaskNotes>
      <span v-else-if="!live && !icon" aria-hidden="true">{{ state.label }}</span>
    </div>
    <slot name="text" />

    <div class="task-card__foot">
      <div class="task-card__facts"><TaskNotes v-if="below && (notes.length || $slots.notes)" :notes="notes"><slot name="notes" /></TaskNotes><slot name="facts" /></div>
      <div class="task-card__end">
        <span class="task-card__size"><slot name="size" /></span>
        <span v-if="waited || row" class="task-card__waited" :title="waited && t('Waiting for {0}', { as: 'time' }, waited)">{{ waited }}</span>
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
  gap: 5px;
  padding: 11px 13px; /* with its edge as far in as the head of its column */
  background: var(--bg-card);
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  transition: border-color var(--dur-hover);
  /* A long column is laid out only where it is seen. */
  content-visibility: auto;
  contain-intrinsic-size: auto 92px;
}
.task-card--over {
  background: color-mix(in srgb, var(--bg-card) 60%, transparent);
}
.task-card:hover {
  border-color: var(--ink-4);
}
.task-card--open,
.task-card--open:hover {
  border-color: var(--ink-4);
  box-shadow: 0 0 0 1px var(--ink-4);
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
  padding-right: 52px; /* the corner */
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  line-height: 20px;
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
  top: 10px;
  right: 14px;
  display: flex;
  align-items: center;
  gap: 4px;
  height: 24px;
}
/* What else can be done with a card is there for whoever is at it, and keeps its place. */
@media (hover: hover) {
  .task-card:not(:hover, :focus-within) .task-card__corner > :deep(.icon-btn:not([aria-expanded='true'])) {
    opacity: 0;
  }
}
.task-card__state {
  display: flex;
  align-items: flex-start;
  gap: 5px;
  font-size: var(--fs-sm);
  line-height: 1.4;
  color: var(--ink-2);
}
/* One line, whose height is the same whatever it says: what is done changes every few seconds. */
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
  display: flex;
  min-width: 0;
  margin-right: 7px;
  font-variant-numeric: tabular-nums;
}
.task-card__lasts {
  flex: none;
  white-space: pre;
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
  min-height: 20px;
  font-size: var(--fs-sm);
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
.task-card__size:empty,
.task-card:not(.task-card--row) .task-card__steps:empty {
  display: none;
}
.task-card__steps {
  display: inline-flex;
  align-items: center;
  gap: 2px;
}
/* The times of a column stand under each other, and the next step is the last thing. */
.task-card__waited,
.task-card__steps:first-child,
.task-card__size:empty + .task-card__steps {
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
.task-card--row:hover {
  background: var(--bg-hover);
}
.task-card--row.task-card--open {
  background: var(--bg-active);
  box-shadow: none;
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
/* It gives way last, and by letters. */
.task-card--row .task-card__link {
  display: block;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.task-card--row .task-card__state {
  flex: 0 9999 auto;
  min-width: 0;
  height: 1.4em;
  overflow: hidden;
  color: var(--ink-3);
}
.task-card--row .task-card__live {
  --words: var(--ink-3);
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
/* Beside an open task a line has its title, how it stands and its step. */
@container tasks (max-width: 640px) {
  .task-card--row :is(.task-card__facts, .task-card__size, .task-card__waited) {
    display: none;
  }
}
@media (max-width: 768px) {
  .task-line {
    width: auto;
    margin-inline: calc(-1 * var(--row-reach)); /* its sign on the edge of the page */
    content-visibility: auto;
    contain-intrinsic-size: auto 54px;
  }
  /* The measures of ui/ListCard.vue, whose cards are the same thing in the work of a project. */
  .task-card {
    gap: 2px;
    padding: 11px 12px 11px 14px;
  }
  .task-card__title {
    padding-right: 24px; /* no menu in the corner */
    line-height: 1.4;
  }
  .task-card__facts {
    flex: 1;
  }
  .task-card__end {
    display: contents;
  }
  .task-card__steps {
    flex: 1 0 100%;
    gap: 8px;
    margin: 7px 0 0;
  }
}
</style>
