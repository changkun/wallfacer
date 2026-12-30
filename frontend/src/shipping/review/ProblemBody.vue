<script setup lang="ts">
// What is below the name of a problem: its place, the lines of it, what goes wrong, and whether
// it becomes a part of the review.
import { computed, ref } from 'vue';
import type { ReviewFinding } from '../../api/types.gen';
import CommentForm from '../../comments/CommentForm.vue';
import { highlightLines } from '../../lib/highlight';
import { placeOf, type DiffFile, type DiffLine } from '../../task/open/diff';
import AppIcon from '../../ui/AppIcon.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import { lineOf, type ReviewComment } from './draft';

const props = defineProps<{ finding: ReviewFinding; files: readonly DiffFile[]; same: boolean; kept?: ReviewComment; dropped: boolean }>();
const emit = defineEmits<{ decide: [take: boolean]; write: [text: string]; /** The person wants to see it among the changes. */ show: [at: string] }>();

const AROUND = 2;
const writing = ref(false);
const place = computed(() => `${props.finding.path.split('/').at(-1)}${props.finding.line ? `:${props.finding.line}` : ''}`);
const found = computed(() => lineOf(props.files, props.finding, props.same));

const isCode = ({ kind }: DiffLine) => kind !== 'cut' && kind !== 'note';
const lines = computed(() => {
  if (!found.value) return [];
  const { file, at } = found.value;
  // What is around it, up to where the changes leave something out.
  let [from, to] = [at, at];
  while (from > 0 && at - from < AROUND && isCode(file.lines[from - 1]!)) from--;
  while (to < file.lines.length - 1 && to - at < AROUND && isCode(file.lines[to + 1]!)) to++;
  const part = file.lines.slice(from, to + 1);
  const colours = highlightLines(part.map((l) => l.text), file.path);
  return part.map((line, i) => ({ line, html: colours?.[i], here: from + i === at }));
});
/** The title stands above it already, unless the person has changed that. */
const text = computed(() => {
  const says = props.kept?.text ?? props.finding.text;
  return says.startsWith(`${props.finding.title}\n\n`) ? says.slice(props.finding.title.length + 2) : says;
});

function decide(take: boolean) {
  writing.value = false;
  emit('decide', take);
}
</script>

<template>
  <div class="problem-body">
    <button v-if="found" type="button" class="problem-body__place reach" :title="`Show ${finding.path} in the changes`" @click="emit('show', placeOf(found.file, found.line))">{{ place }}</button>
    <span v-else class="problem-body__place" :title="finding.path">{{ place }}</span>
    <div v-if="lines.length" class="problem__code">
      <div v-for="({ line, html, here }, i) in lines" :key="i" :class="[`is-${line.kind}`, { 'is-here': here }]">
        <span class="problem__no">{{ line.newLine ?? line.oldLine }}</span>
        <!-- The colours come from highlight.js, which escapes the code. -->
        <!-- eslint-disable-next-line vue/no-v-html -->
        <code v-if="html !== undefined" class="hljs" v-html="html" />
        <code v-else>{{ line.text }}</code>
      </div>
    </div>
    <CommentForm
      v-if="kept && writing" :model-value="kept.text" :label="`Comment on ${place}`" verb="OK" undo="Drop"
      :send="() => { writing = false; }" @update:model-value="emit('write', $event)" @undo="decide(false)"
    />
    <MarkdownText v-else class="problem-body__text" typed :text="text" />
    <div v-if="!writing" class="problem-body__foot">
      <button v-if="!kept" type="button" class="btn quiet lead" title="Adds it to your review" @click="decide(true)">Keep</button>
      <button v-if="kept" type="button" class="btn quiet lead" aria-label="Edit comment" title="Edit comment" @click="writing = true">Edit</button>
      <button v-if="!dropped" type="button" class="btn quiet" title="Leaves it out of your review" @click="decide(false)">Drop</button>
    </div>
  </div>
</template>

<style scoped>
.problem-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.problem-body__place {
  align-self: flex-start;
  padding: 0;
  border: none;
  background: none;
  color: var(--ink-3);
  font: inherit;
  font-size: var(--fs-sm);
  overflow-wrap: anywhere;
  text-align: left;
}
button.problem-body__place {
  cursor: pointer;
}
button.problem-body__place:hover {
  color: var(--ink);
}
.problem__code {
  padding: 6px 0;
  border-radius: var(--r-sm);
  background: var(--tint-neutral);
  font: 11.5px / 1.6 var(--font-mono);
}
.problem__code > div {
  display: grid;
  grid-template-columns: 40px 1fr;
}
.problem__code > .is-here {
  background: color-mix(in srgb, var(--ink) 9%, transparent);
}
.problem__code > .is-del > code {
  opacity: 0.6;
  text-decoration: line-through;
}
.problem__no {
  padding-right: 10px;
  color: var(--ink-2);
  text-align: right;
  font-variant-numeric: tabular-nums;
  user-select: none;
}
.problem__code code {
  min-width: 0;
  padding: 0 12px 0 0;
  background: none;
  font: inherit;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
.problem-body__text {
  color: var(--ink);
  font-size: var(--fs-base);
  line-height: 1.5;
}
.problem-body__foot {
  display: flex;
  gap: 8px;
}
</style>
