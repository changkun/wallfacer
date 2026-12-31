<script setup lang="ts">
// A text of the plan, to be read: the text, and beside it its contents or the
// comments on it. Where there is no room beside the text, a comment opens below its lines,
// and the contents from the bar.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import CommentCard from '../comments/CommentCard.vue';
import CommentForm from '../comments/CommentForm.vue';
import { useGiving } from '../comments/giving';
import SendComments from '../comments/SendComments.vue';
import { useThreadStore } from '../comments/threads';
import { t } from '../i18n';
import { renderDocument, renderMarkdown } from '../lib/markdown';
import { enhanceMermaid } from '../ui/diagram/diagrams';
import { getStored, setStored } from '../lib/storage';
import { PHONE, useMedia, useSize } from '../lib/useSize';
import AppIcon from '../ui/AppIcon.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import AtFoot from '../ui/AtFoot.vue';
import { barIsTight, useBarCommands } from '../ui/bar';
import InBar from '../ui/InBar.vue';
import { useWideTables } from '../ui/goesOn';
import { bringIntoView } from '../ui/motion';
import BelowLine from './BelowLine.vue';
import CommentMargin from './CommentMargin.vue';
import ContentsButton from './ContentsButton.vue';
import ContentsList from './ContentsList.vue';
import { useSharingStore } from './sharing';
import { specTarget } from './specPath';
import { withoutTitle } from './specText';
import { blockAt, blocksOf, mark, selectedLines, threadsAt, type Selected } from './textLines';
import { besideText, toSend, type Beside } from './threads';
import { useHeadings } from './useHeadings';
import { useReadOn } from './useReadOn';
import { useSpecLink } from './useSpecLink';

const props = defineProps<{
  text: string;
  /** The file it is from. Without one, it is what a person or an agent wrote. */
  path?: string;
  folder?: string;
  archived?: boolean;
  /** How many lines of the file are above the text. Without it, nobody can comment. */
  above?: number;
}>();

const HIDDEN_KEY = 'wallfacer-spec-toc-collapsed';
/** From this width on, there is room beside the text. */
const WIDE = 820;

const router = useRouter();
const link = useSpecLink();
const comments = useThreadStore();
const sharing = useSharingStore();

const host = ref<HTMLElement | null>(null);
const body = ref<HTMLElement | null>(null);
const wide = computed(() => size.width >= WIDE);
const size = useSize(host);
const phone = useMedia(PHONE);

const html = computed(() => (props.path ? renderDocument(withoutTitle(props.text), { sourceLines: true }) : renderMarkdown(props.text)));
const { headings, current, go } = useHeadings(body, () => html.value);
const hasContents = computed(() => headings.value.length > 1);
useReadOn(body);

// ---- comments ----
const at = computed(() => (props.path && props.above !== undefined ? { path: props.path, folder: props.folder ?? '', above: props.above } : null));
const all = computed(() => (at.value ? besideText(comments.of(''), at.value) : []));
const resolvedToo = ref(false);
const threads = computed(() => (resolvedToo.value ? all.value : all.value.filter((t) => !t.resolved)));
const resolved = computed(() => all.value.filter((t) => t.resolved));
const unsent = computed(() => (at.value ? toSend(comments.of(''), at.value) : []));
const note = (of: Beside) => (sharing.on && !of.thread.shared ? t('Only on this computer') : undefined);
// The lines of another version of the text are elsewhere.
watch(() => props.text, () => { if (at.value) void comments.load(''); });
/** The one that is open beside the text. */
const shown = ref('');
const writing = ref<Selected | null>(null);

// ---- what is beside the text ----
type Side = 'contents' | 'comments' | '';
const chosen = ref<Side | null>(null);
const side = computed<Side>(() => {
  const usual: Side = threads.value.length ? 'comments' : getStored(HIDDEN_KEY) === '1' ? '' : 'contents';
  const wanted = chosen.value ?? usual;
  if (wanted === 'comments') return at.value ? 'comments' : '';
  return wanted === 'contents' && hasContents.value ? 'contents' : '';
});
function beside(what: Side) {
  chosen.value = what;
  if (what !== 'comments') setStored(HIDDEN_KEY, what ? '0' : '1');
}

// ---- what is below a line ----
/** The threads on the block that was pressed, and how far below the first line of the first one it is. */
const pressed = ref<{ ids: string[]; by: number } | null>(null);
const below = computed(() => threads.value.filter((t) => pressed.value?.ids.includes(t.id)));
const line = computed(() => (below.value.length ? below.value[0].from + pressed.value!.by : 0));
/** Opens the threads on the block that a line is in. */
function openBelow(on: number) {
  const here = threadsAt(body.value!, threads.value, on);
  pressed.value = here.length ? { ids: here.map((t) => t.id), by: on - here[0].from } : null;
}
function show(which: Beside | undefined) {
  if (!which || !body.value) return;
  openBelow(which.to);
  bringIntoView(blockAt(blocksOf(body.value), which.to)?.el, { block: 'start' });
}
const open = computed(() => threads.value.filter((t) => !t.resolved));
const next = () => show(open.value[(open.value.findIndex((t) => t.id === below.value.at(-1)?.id) + 1) % open.value.length]);
const offersNext = computed(() => !wide.value && open.value.length > 0);
useBarCommands(() => (offersNext.value ? [{ id: 'next-comment', label: t('Next comment'), icon: 'chat', run: next }] : []));
async function showResolved() {
  resolvedToo.value = wide.value || !resolvedToo.value;
  await nextTick();
  if (wide.value) beside('comments');
  else if (resolvedToo.value) show(resolved.value[0]);
}

const WRITING = 'writing';
async function paint() {
  await nextTick();
  if (!body.value) return;
  const about = writing.value;
  mark(body.value, [...about ? [{ id: WRITING, from: about.from, to: about.to, resolved: false }] : [], ...threads.value], {
    open: about ? [WRITING] : wide.value ? [shown.value] : below.value.map((t) => t.id), buttons: !wide.value,
  });
}
watch([threads, shown, below, writing, wide, html], paint);
onMounted(paint);
watch([html, body], () => { void enhanceMermaid(body.value); }, { flush: 'post' });
useWideTables(body, () => html.value);

function toggle(id: string) {
  shown.value = shown.value === id ? '' : id;
}
function press(mark: HTMLElement) {
  if (wide.value) {
    shown.value = mark.dataset.thread!;
    beside('comments');
  } else if (mark.dataset.open !== undefined) {
    pressed.value = null;
  } else {
    openBelow(Number(mark.closest<HTMLElement>('[data-source-line]')!.dataset.sourceLine));
  }
}
function onClick(e: MouseEvent) {
  const target = e.target as HTMLElement;
  if (target.closest('[data-below]')) return;
  const marked = target.closest<HTMLElement>('[data-thread]');
  const to = specTarget(target.closest('a')?.getAttribute('href') ?? '', props.path ?? '', props.archived);
  if (to && !e.metaKey && !e.ctrlKey && !e.shiftKey) {
    e.preventDefault();
    void router.push({ ...link(to.path, props.folder), hash: to.heading ? `#${to.heading}` : '' });
  } else if (marked && !writing.value && !target.closest('a')) {
    press(marked);
  }
}
function onKeydown(e: KeyboardEvent) {
  const target = e.target as HTMLElement;
  if ((e.key !== 'Enter' && e.key !== ' ') || target.dataset.thread === undefined) return;
  e.preventDefault();
  press(target);
}

// ---- a comment on a selection ----
const selection = ref<Selected | null>(null);
let timer: ReturnType<typeof setTimeout> | undefined;
function onSelection() {
  clearTimeout(timer);
  timer = setTimeout(() => {
    selection.value = at.value && !writing.value && body.value ? selectedLines(body.value, window.getSelection(), props.text) : null;
  }, 200);
}
// The button is where the text was, and would stay there. That of a phone is at its foot,
// because the phone has its own menu at the text.
const drop = () => { if (!phone.value) selection.value = null; };
onMounted(() => {
  document.addEventListener('selectionchange', onSelection);
  document.addEventListener('scroll', drop, { capture: true, passive: true });
});
onBeforeUnmount(() => {
  clearTimeout(timer);
  document.removeEventListener('selectionchange', onSelection);
  document.removeEventListener('scroll', drop, { capture: true });
});
function write() {
  writing.value = selection.value;
  selection.value = null;
  window.getSelection()?.removeAllRanges();
  if (wide.value) beside('comments');
}
const stopWriting = () => { writing.value = null; };
function written() {
  const { to } = writing.value!;
  stopWriting();
  if (!wide.value) openBelow(blockAt(blocksOf(body.value!), to)!.line);
}
const give = useGiving();
async function send(text: string, atOnce: boolean) {
  const { path, folder, above } = at.value!;
  const { from, to, lines } = writing.value!;
  const thread = await comments.begin('', { folder, path, from: from + above, to: to + above, lines, text });
  if (atOnce) give('', thread);
}
</script>

<template>
  <div ref="host" class="reading" :class="{ 'has-side': wide && side }">
    <ContentsButton v-if="hasContents && !(wide && side)" :headings="headings" :current="current" :beside="wide" @go="go" @beside="beside('contents')" />
    <InBar v-if="offersNext && !barIsTight" place="tools"><button type="button" class="btn quiet" aria-label="Next comment" title="Next comment" @click="next">Next</button></InBar>

    <!-- eslint-disable-next-line vue/no-v-html -->
    <div ref="body" class="reading__text prose-content" :class="{ 'is-file': path }" v-html="html" @click="onClick" @keydown="onKeydown" />

    <aside v-if="wide && side" class="reading__side">
      <div class="reading__top cover cover--head">
        <div class="tabs">
          <button v-if="hasContents" type="button" class="tab" :aria-pressed="side === 'contents'" @click="beside('contents')">Contents</button>
          <button v-if="at" type="button" class="tab" :aria-pressed="side === 'comments'" @click="beside('comments')">Comments</button>
          <button type="button" class="icon-btn sm reading__close" title="Hide this column" aria-label="Hide this column" @click="beside('')"><AppIcon name="close" :size="12" /></button>
        </div>
        <div v-if="side === 'comments' && (unsent.length || resolved.length)" class="reading__all">
          <SendComments :of="unsent" short />
          <AppSwitch v-if="resolved.length" :on="resolvedToo" label="Resolved" @change="resolvedToo = $event" />
        </div>
      </div>
      <ContentsList v-if="side === 'contents'" class="reading__contents" :headings="headings" :current="current" @go="go" />
      <template v-else-if="body">
        <p v-if="!threads.length && !writing" class="reading__none">Select some text to comment on it.</p>
        <CommentMargin :root="body" :threads="threads" :open="shown" :writing-at="writing?.from" :note="note" @toggle="toggle">
          <div class="reading__write"><CommentForm label="Write a comment" verb="Comment" undo="Cancel" agent :send="send" @sent="written" @undo="stopWriting" /></div>
        </CommentMargin>
      </template>
    </aside>

    <button v-if="resolved.length && !(wide && side)" type="button" class="btn quiet at-edge reading__resolved" :aria-expanded="wide ? undefined : resolvedToo" @click="showResolved">
      {{ resolved.length }} resolved <AppIcon v-if="!wide" :name="resolvedToo ? 'chevron-up' : 'chevron-down'" :size="12" />
    </button>
    <template v-if="!wide">
      <BelowLine v-if="body && (writing || below.length)" :root="body" :html="html" :line="writing?.to ?? line">
        <div class="reading__below">
          <CommentForm v-if="writing" label="Write a comment" verb="Comment" undo="Cancel" agent :send="send" @sent="written" @undo="stopWriting" />
          <template v-else><CommentCard v-for="t in below" :key="t.id" about="" :thread="t.thread" :note="note(t)" :open="t.resolved" @update:open="pressed = null" /></template>
        </div>
      </BelowLine>
      <template v-if="unsent.length">
        <AtFoot v-if="phone" as="step"><SendComments :of="unsent" /></AtFoot>
        <InBar v-else place="tools"><SendComments :of="unsent" /></InBar>
      </template>
    </template>

    <AtFoot v-if="phone && selection" as="button"><button type="button" class="btn" @mousedown.prevent @click="write"><AppIcon name="chat" :size="14" /> Comment</button></AtFoot>
    <Teleport v-else to="body">
      <button
        v-if="selection" type="button" class="btn sm reading__comment" :style="{ left: `${selection.at.left + selection.at.width / 2}px`, top: `${Math.max(8, selection.at.top - 34)}px` }"
        @mousedown.prevent @click="write"
      ><AppIcon name="chat" :size="13" /> Comment</button>
    </Teleport>
  </div>
</template>

<style scoped>
.reading {
  position: relative;
  min-width: 0;
}
.reading.has-side {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 260px;
  gap: 40px;
}
.reading__text {
  min-width: 0;
  max-width: 760px;
  overflow-wrap: break-word;
}
.reading__text :deep(:is(h1, h2, h3, h4)) {
  scroll-margin-top: 16px;
}
.reading__text :deep([data-thread]) {
  color: inherit;
  background: var(--tint-amber);
  cursor: pointer;
}
.reading__text :deep([data-thread][data-resolved]) {
  background: var(--tint-neutral);
}
.reading__text :deep([data-thread][data-open]) {
  background: color-mix(in srgb, var(--warn) 34%, transparent);
}
.reading__side {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
}
/* It lies over the comments that scroll. */
.reading__top {
  position: sticky;
  top: 0;
  z-index: 1;
  flex: none;
}
/* Its words stand at the edge of the column. */
.reading__top > .tabs {
  margin-left: -10px;
}
@media (max-width: 860px) {
  .reading__top > .tabs {
    margin-left: 0;
  }
}
.reading__top > .tabs > [aria-pressed="true"] {
  color: var(--ink);
}
.reading__close {
  margin-left: auto;
}
.reading__all {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 0;
}
.reading__all .app-switch {
  gap: 6px;
  margin-left: auto;
  font-size: var(--fs-sm);
  color: var(--ink-2);
}
.reading__contents {
  position: sticky;
  top: var(--h-control);
  max-height: calc(100dvh - 140px);
  margin-left: -6px;
  overflow-y: auto;
}
.reading__none {
  margin: 4px 0;
  color: var(--ink-3);
}
.reading__write {
  padding: 8px 10px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.reading__below {
  margin: 6px 0 14px;
  font-family: var(--font-sans);
}
.reading__resolved {
  margin-top: 12px;
}
.reading__comment {
  position: fixed;
  z-index: var(--z-layer);
  transform: translateX(-50%);
  box-shadow: var(--sh-pop);
}
</style>
