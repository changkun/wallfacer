<script setup lang="ts">
// The changes to one file. With comments allowed, each line has a button that
// opens a field below it. Who shows the file keeps what is written there.
import { computed, nextTick, ref, watch } from 'vue';
import { plural } from '../../lib/format';
import { fileSource } from '../../chat/mentions';
import AppIcon from '../../ui/AppIcon.vue';
import MarkdownField from '../../ui/markdown/MarkdownField.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import { commentOn, placeOf, type DiffFile, type DiffLine, type LineComment } from './diff';
import { highlight } from './highlight';

const props = defineProps<{
  file: DiffFile;
  /** Those on its lines, and maybe on other files. Without a list, lines cannot be commented on. */
  comments?: readonly LineComment[];
  /** What becomes of a comment, said below its field. */
  note?: string;
  /** The line to show, as placeOf names it. */
  target?: string;
}>();

const emit = defineEmits<{ comment: [comment: LineComment]; remove: [at: string] }>();

const LONG = 400;
const open = ref(props.file.lines.length <= LONG);
const writing = ref('');
const root = ref<HTMLElement | null>(null);
const field = ref<InstanceType<typeof MarkdownField>[]>([]);

// Colours take time on a long file, and are not needed while it is closed.
const colours = computed(() => (open.value ? highlight(props.file) : null));
const place = (line: DiffLine) => placeOf(props.file, line);
const byPlace = computed(() => new Map((props.comments ?? []).map((c) => [c.at, c])));
const count = computed(() => props.file.lines.filter((l) => l.kind !== 'hunk' && l.kind !== 'note' && byPlace.value.has(place(l))).length);

const what = computed(() => ({ added: 'New', deleted: 'Deleted', moved: `Moved from ${props.file.from}`, changed: '' }[props.file.change]));
const why = computed(() => (props.file.binary ? 'A binary file, which cannot be shown here.' : 'No line was changed.'));

async function write(line: DiffLine) {
  if (!byPlace.value.has(place(line))) emit('comment', commentOn(props.file, line, ''));
  writing.value = place(line);
  await nextTick();
  field.value[0]?.focus();
}
/** Leaves the field; a comment without words goes away. */
function finish(at: string) {
  if (writing.value === at) writing.value = '';
  if (!byPlace.value.get(at)?.text.trim()) emit('remove', at);
}
function onKeydown(e: KeyboardEvent, at: string) {
  if (e.key !== 'Escape' && !(e.key === 'Enter' && (e.metaKey || e.ctrlKey))) return;
  // It ends the comment; the dialog and the message stay as they are.
  e.preventDefault();
  e.stopPropagation();
  finish(at);
}

watch(() => props.target, async (at) => {
  const line = at && props.file.lines.find((l) => place(l) === at);
  if (!line) return;
  open.value = true;
  await nextTick();
  root.value?.querySelector(`[data-at="${CSS.escape(at)}"]`)?.scrollIntoView({ block: 'center' });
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
      <span v-if="count" class="diff-file__quiet">{{ plural(count, 'comment') }}</span>
      <span class="diff-file__sums"><span v-if="file.adds" class="is-add">+{{ file.adds }}</span> <span v-if="file.dels" class="is-del">−{{ file.dels }}</span></span>
    </header>
    <p v-if="!open && file.lines.length > LONG" class="diff-file__quiet diff-file__long">{{ plural(file.lines.length, 'line') }}</p>
    <p v-else-if="open && !file.lines.length" class="diff-file__quiet diff-file__long">{{ why }}</p>
    <div v-if="open && file.lines.length" class="diff-lines" :class="{ 'diff-lines--open': comments }">
      <template v-for="(line, i) in file.lines" :key="i">
        <div v-if="line.kind === 'hunk'" class="diff-line is-hunk"><span class="diff-line__code">{{ line.text }}</span></div>
        <div v-else-if="line.kind === 'note'" class="diff-line is-hunk"><span class="diff-line__code">{{ line.text }}</span></div>
        <template v-else>
          <div class="diff-line" :class="[`is-${line.kind}`, { 'is-target': target === place(line) }]" :data-at="place(line)">
            <span class="diff-line__no">{{ line.oldLine }}</span>
            <span class="diff-line__no">{{ line.newLine }}</span>
            <button
              v-if="comments" type="button" class="diff-line__add" :class="{ on: byPlace.has(place(line)) }"
              :aria-label="`Comment on line ${line.newLine ?? line.oldLine}`" title="Comment on this line" @click="write(line)"
            ><span class="diff-line__badge"><AppIcon :name="byPlace.has(place(line)) ? 'chat' : 'add'" :size="11" /></span></button>
            <!-- The colours come from highlight.js, which escapes the code. -->
            <!-- eslint-disable-next-line vue/no-v-html -->
            <span v-if="colours" class="diff-line__code hljs" v-html="colours[i]" />
            <span v-else class="diff-line__code">{{ line.text }}</span>
          </div>
          <div v-if="byPlace.has(place(line))" class="diff-comment">
            <MarkdownField
              v-if="writing === place(line)" ref="field" :model-value="byPlace.get(place(line))!.text" :rows="2" small :sources="[fileSource]"
              :label="`Comment on line ${line.newLine ?? line.oldLine}`" placeholder="What should be different here?"
              @update:model-value="emit('comment', commentOn(file, line, $event))" @keydown="onKeydown($event, place(line))"
            >
              <span class="diff-file__quiet diff-comment__note">{{ note }}</span>
              <button type="button" class="btn quiet" @click="emit('remove', place(line))">Remove</button>
              <button type="button" class="btn sm" @click="finish(place(line))">OK</button>
            </MarkdownField>
            <div v-else class="diff-comment__text">
              <MarkdownText typed :text="byPlace.get(place(line))!.text || 'Nothing written yet'" @click="write(line)" />
              <button type="button" class="icon-btn sm" aria-label="Change the comment" title="Change the comment" @click="write(line)"><AppIcon name="edit" :size="13" /></button>
            </div>
          </div>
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
  top: var(--pane-top, 0px);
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
.diff-file__long {
  max-width: none;
  margin: 0;
  padding: 8px 14px;
}
.diff-file__sums {
  flex: none;
  font: var(--fw-medium) var(--fs-10) / 1.4 var(--font-sans);
  font-variant-numeric: tabular-nums;
}
.is-add { --side: var(--ok); --side-ink: var(--ok-ink); }
.is-del { --side: var(--err); --side-ink: var(--err-ink); }
.diff-file__sums > span {
  color: var(--side-ink);
}
.diff-lines {
  --margin: 0px;
  padding: 4px 0;
  font: 11.5px / 1.6 var(--font-mono);
  letter-spacing: 0;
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
.diff-line.is-hunk {
  grid-template-columns: 1fr;
  margin: 4px 0;
  padding: 2px 14px;
  background: var(--bg-sunk);
  color: var(--ink-3);
}
.diff-line.is-target {
  outline: 2px solid var(--accent-ring);
  outline-offset: -2px;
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
.diff-line.is-hunk > .diff-line__code {
  padding: 0;
}
/* The sign is no part of the code, so that copying leaves it out. */
.diff-line.is-add > .diff-line__code::before,
.diff-line.is-del > .diff-line__code::before {
  position: absolute;
  left: calc(var(--margin) + 94px);
  color: var(--side-ink);
}
.diff-line.is-add > .diff-line__code::before { content: "+"; }
.diff-line.is-del > .diff-line__code::before { content: "−"; }
/* The button lies over the numbers of the line. */
.diff-line__add {
  position: absolute;
  inset: 0 auto 0 0;
  width: calc(var(--margin) + 88px);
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
.diff-line__add:focus-visible > .diff-line__badge,
.diff-line__add.on > .diff-line__badge {
  opacity: 1;
}
.diff-comment {
  margin: 4px 14px 6px calc(var(--margin) + 106px);
  font-family: var(--font-sans);
}
.diff-comment__note {
  margin-left: auto;
}
.diff-comment__text {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  padding: 6px 6px 6px 12px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.diff-comment__text > .markdown-text {
  flex: 1;
  font-size: var(--fs-base);
  line-height: 1.5;
  cursor: pointer;
}
@media (max-width: 720px) {
  .diff-line {
    grid-template-columns: 34px 1fr;
  }
  .diff-line__add {
    width: calc(var(--margin) + 34px);
  }
  .diff-line > .diff-line__no:first-child {
    display: none;
  }
  .diff-line.is-del > .diff-line__no:first-child {
    display: block;
  }
  .diff-line.is-del > .diff-line__no + .diff-line__no {
    display: none;
  }
  .diff-line.is-add > .diff-line__code::before,
  .diff-line.is-del > .diff-line__code::before {
    left: calc(var(--margin) + 40px);
  }
  .diff-comment {
    margin-left: 14px;
  }
}
</style>
