<script setup lang="ts">
// The changes to one file. Whoever shows it says below which lines there is something,
// and puts it there. Where comments can be written, each line has a button for one.
//
// On a phone the files of a change are a list, and a press opens one.
import { computed, nextTick, ref, watch } from 'vue';
import type { RouteLocationRaw } from 'vue-router';
import { t } from '../../i18n';
import { highlightLines } from '../../lib/highlight';
import { PHONE, useMedia } from '../../lib/useSize';
import AppIcon from '../../ui/AppIcon.vue';
import ChangeSize from '../../ui/ChangeSize.vue';
import { placeOf, type DiffFile, type DiffLine } from './diff';

const props = defineProps<{
  file: DiffFile;
  /** Whether it is one of several. */
  several?: boolean;
  /** Whether it begins closed at every width, so that the files of a change are a list first. */
  folded?: boolean;
  /** The lines with something below them, as placeOf names them, and maybe some of other files. */
  below?: ReadonlySet<string>;
  /** Whether lines can be commented on. */
  commentable?: boolean;
  /** The line to show, as placeOf names it. */
  target?: string;
  /** Where the file is as a whole. */
  whole?: RouteLocationRaw;
}>();

const emit = defineEmits<{ comment: [line: DiffLine] }>();
defineSlots<{
  below(props: { line: DiffLine; at: string }): unknown;
  /** In place of the lines: a file that is all new, as it reads. */
  read?(): unknown;
}>();

const LONG = 400;
const phone = useMedia(PHONE);
const open = ref(props.file.lines.length <= LONG && !props.folded && !(props.several && phone.value));
const root = ref<HTMLElement | null>(null);

// Colours take time on a long file, and are not needed while it is closed.
const isCode = ({ kind }: DiffLine) => kind !== 'cut' && kind !== 'note';
const colours = computed(() => (open.value ? highlightLines(props.file.lines.map((l) => (isCode(l) ? l.text : '')), props.file.path) : null));
const place = (line: DiffLine) => placeOf(props.file, line);
const has = (line: DiffLine) => !!props.below?.size && isCode(line) && props.below.has(place(line));
const count = computed(() => props.file.lines.filter(has).length);

const what = computed(() => ({ added: t('New', { as: 'file' }), deleted: t('Deleted'), moved: t('Moved from {0}', props.file.from), changed: '' }[props.file.change]));
/** Every line is new, or every line is gone. */
const oneSide = computed(() => ['add', 'del'].some((side) => props.file.lines.every((line) => line.kind === side || !isCode(line))));
/** Beside a line, its number before and after; where all of the file is on one side, the one there is. */
const numbers = (line: DiffLine) => (oneSide.value ? [line.newLine ?? line.oldLine] : [line.oldLine, line.newLine]);
const why = computed(() => (props.file.binary ? t('Binary file not shown.') : t('No changed lines.')));

watch(() => props.target, async (at) => {
  const index = at ? props.file.lines.findIndex((l) => place(l) === at) : -1;
  if (index < 0) return;
  open.value = true;
  await nextTick();
  root.value?.querySelector(`[data-line="${index}"]`)?.scrollIntoView({ block: 'center' });
}, { immediate: true, flush: 'post' });
</script>

<template>
  <article ref="root" class="diff-file">
    <header>
      <button type="button" class="diff-file__name" :aria-expanded="open" @click="open = !open">
        <AppIcon :name="open ? 'chevron-down' : 'chevron-right'" :size="12" />
        <span class="path-line" :title="file.path">{{ file.path }}</span>
      </button>
      <span v-if="what" class="diff-file__quiet">{{ what }}</span>
      <span v-if="count" class="diff-file__quiet">{{ tn(count, '{0} comment', '{0} comments') }}</span>
      <ChangeSize v-if="file.adds || file.dels" :added="file.adds" :removed="file.dels" />
      <RouterLink v-if="whole" class="icon-btn sm" :to="whole" title="Open file" aria-label="Open file"><AppIcon name="file" :size="13" /></RouterLink>
    </header>
    <p v-if="open && !file.lines.length" class="diff-file__quiet diff-file__why">{{ why }}</p>
    <slot v-else-if="open && $slots.read" name="read" />
    <div v-else-if="open" class="diff-lines" :class="{ 'diff-lines--open': commentable, 'diff-lines--one-side': oneSide }">
      <template v-for="(line, i) in file.lines" :key="i">
        <template v-if="line.kind === 'cut'"><div v-if="i || line.text" class="diff-cut" role="separator" :aria-label="line.text || undefined">{{ line.text }}</div></template>
        <p v-else-if="line.kind === 'note'" class="diff-note">{{ line.text }}</p>
        <template v-else>
          <div class="diff-line" :class="[`is-${line.kind}`, { 'is-target': target === place(line) }]" :data-line="i">
            <span v-for="(no, at) in numbers(line)" :key="at" class="diff-line__no">{{ no }}</span>
            <button
              v-if="commentable" type="button" class="diff-line__add" :aria-label="t('Comment on line {0}', line.newLine ?? line.oldLine)" title="Comment on this line" @click="emit('comment', line)"
            ><span class="diff-line__badge"><AppIcon name="add" :size="11" /></span></button>
            <!-- The colours come from highlight.js, which escapes the code. -->
            <!-- eslint-disable-next-line vue/no-v-html -->
            <span v-if="colours" class="diff-line__code hljs" v-html="colours[i]" />
            <span v-else class="diff-line__code">{{ line.text }}</span>
          </div>
          <div v-if="has(line)" class="diff-below"><slot name="below" :line="line" :at="place(line)" /></div>
        </template>
      </template>
    </div>
  </article>
</template>

<style scoped>
.diff-file {
  overflow: clip;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.diff-file > header {
  position: sticky;
  top: var(--above-files, 0px);
  z-index: 1;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 0 14px 0 4px;
  background: var(--bg-card);
}
.diff-file > header:not(:last-child) {
  border-bottom: 1px solid var(--rule);
}
.diff-file__name {
  min-height: var(--touch);
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 8px 6px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  font: var(--fw-medium) var(--fs-sm) / 1.4 var(--font-sans);
  color: var(--ink);
  text-align: left;
  cursor: pointer;
}
/* The whole row opens the file; what else can be pressed lies over it. */
.diff-file__name::before {
  content: "";
  position: absolute;
  inset: 0;
}
.diff-file > header > a {
  position: relative;
}
.diff-file__name > svg {
  flex: none;
  color: var(--ink-4);
}
.diff-file__quiet {
  flex: none;
  max-width: 50%;
  overflow: hidden;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.diff-file__why {
  max-width: none;
  margin: 0;
  padding: 8px 14px;
}
.is-add { --side: var(--ok); --side-ink: var(--ok-ink); }
.is-del { --side: var(--err); --side-ink: var(--err-ink); }
.diff-lines {
  --margin: 0px;
  --numbers: 88px;
  padding: 4px 0;
  font: var(--fs-xs) / 1.6 var(--font-mono);
  letter-spacing: 0;
}
.diff-lines--one-side {
  --numbers: 44px;
  padding: 0;
}
/* Where comments can be written, their marks have a strip of their own. */
.diff-lines--open {
  --margin: 20px;
}
.diff-line {
  position: relative;
  display: grid;
  grid-template-columns: 44px 44px 1fr;
  padding-left: var(--margin);
}
.diff-line.is-add,
.diff-line.is-del {
  background: color-mix(in srgb, var(--side) 9%, transparent);
}
.diff-lines--one-side > .diff-line {
  grid-template-columns: var(--numbers) 1fr;
}
/* Its color goes from the head of the file to its foot. */
.diff-lines--one-side > .diff-line:first-child {
  padding-top: 4px;
}
.diff-lines--one-side > .diff-line:last-child {
  padding-bottom: 4px;
}
/* Lines are left out here: a thin line, with the function in which the next ones are. */
.diff-cut {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 6px 14px;
  overflow-wrap: anywhere;
  color: var(--ink-3);
  user-select: none;
}
.diff-cut::after {
  content: "";
  flex: 1;
  min-width: 24px;
  height: 1px;
  background: var(--rule);
}
.diff-note {
  margin: 4px 14px;
  font-family: var(--font-sans);
  color: var(--ink-3);
}
.diff-line.is-target {
  background: color-mix(in srgb, var(--side, var(--ink)) 20%, transparent);
}
.diff-line__no {
  padding-right: 8px;
  color: var(--ink-3);
  text-align: right;
  user-select: none;
  font-variant-numeric: tabular-nums;
}
.is-add > .diff-line__no,
.is-del > .diff-line__no {
  color: var(--ink-2);
}
.diff-line__code {
  min-width: 0;
  padding: 0 14px 0 18px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  background: none;
}
/* The sign is no part of the code, so that copying leaves it out. */
.diff-line.is-add > .diff-line__code::before,
.diff-line.is-del > .diff-line__code::before {
  position: absolute;
  left: calc(var(--margin) + var(--numbers) + 6px);
  color: var(--side-ink);
}
.diff-line.is-add > .diff-line__code::before { content: "+"; }
.diff-line.is-del > .diff-line__code::before { content: "−"; }
/* The button lies over the numbers of the line. */
.diff-line__add {
  position: absolute;
  inset: 0 auto 0 0;
  width: calc(var(--margin) + var(--numbers));
  padding: 0;
  border: none;
  background: none;
  cursor: pointer;
}
.diff-line__badge {
  position: absolute;
  top: 0;
  left: 4px;
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  border-radius: var(--r-xs);
  background: var(--ink);
  color: var(--bg-card);
  opacity: 0;
}
.diff-line:hover .diff-line__badge,
.diff-line__add:focus-visible > .diff-line__badge {
  opacity: 1;
}
.diff-below {
  margin: 4px 14px 6px calc(var(--margin) + var(--numbers) + 18px);
  font-family: var(--font-sans);
}
@media (max-width: 720px) {
  .diff-lines {
    --numbers: 34px;
  }
  .diff-line {
    grid-template-columns: var(--numbers) 1fr;
  }
  .diff-line > .diff-line__no:has(+ .diff-line__no) {
    display: none;
  }
  .diff-line.is-del > .diff-line__no:first-child {
    display: block;
  }
  .diff-line.is-del > .diff-line__no + .diff-line__no {
    display: none;
  }
  .diff-below {
    margin-left: 14px;
  }
}
/* On a phone it would be a second bar below that of the page. */
@media (max-width: 860px) {
  .diff-file > header {
    top: 0;
    position: relative;
  }
}
</style>
