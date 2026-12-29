<script setup lang="ts">
// A text of the plan, to be read: the text, and beside it its contents or the
// comments on it. Where there is no room beside the text, both are behind a
// button over it.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import CommentCard from '../comments/CommentCard.vue';
import CommentForm from '../comments/CommentForm.vue';
import SendComments from '../comments/SendComments.vue';
import { ownUnsent, useThreadStore } from '../comments/threads';
import { renderDocument, renderMarkdown } from '../lib/markdown';
import { enhanceMermaid } from '../ui/diagram/diagrams';
import { getStored, setStored } from '../lib/storage';
import { useSize } from '../lib/useSize';
import AppDialog from '../ui/AppDialog.vue';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import CommentMargin from './CommentMargin.vue';
import ContentsList from './ContentsList.vue';
import { useSharingStore } from './sharing';
import { specTarget } from './specPath';
import { withoutTitle } from './specText';
import { mark, selectedLines, type Selected } from './textLines';
import { besideText, isOn, type Beside } from './threads';
import { useHeadings } from './useHeadings';
import { useKeptScroll } from './useKeptScroll';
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

const html = computed(() => (props.path ? renderDocument(withoutTitle(props.text), { sourceLines: true }) : renderMarkdown(props.text)));
const { headings, current, go } = useHeadings(body, () => html.value);
const hasContents = computed(() => headings.value.length > 1);
useKeptScroll(body);

// ---- comments ----
const at = computed(() => (props.path && props.above !== undefined ? { path: props.path, folder: props.folder ?? '', above: props.above } : null));
const resolvedToo = ref(false);
const threads = computed(() => (at.value ? besideText(comments.of(''), at.value, resolvedToo.value) : []));
/** Whether the text has any, resolved ones included. The first one begins with a selection. */
const commented = computed(() => !!at.value && besideText(comments.of(''), at.value, true).length > 0);
const open = computed(() => threads.value.filter((t) => !t.resolved).length);
const toSend = computed(() => (at.value ? ownUnsent(comments.of('').filter((t) => isOn(t, at.value!))) : []));
const note = (t: Beside) => (sharing.on && !t.thread.shared ? 'Only on this computer' : undefined);
// The lines of another version of the text are elsewhere.
watch(() => props.text, () => { if (at.value) void comments.load(''); });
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
const commentsOpen = ref(false);
function beside(what: Side) {
  chosen.value = what;
  if (what !== 'comments') setStored(HIDDEN_KEY, what ? '0' : '1');
}
function showComments() {
  if (wide.value) beside('comments');
  else commentsOpen.value = true;
}

async function paint() {
  await nextTick();
  if (!body.value) return;
  mark(body.value, threads.value);
  for (const el of body.value.querySelectorAll<HTMLElement>('[data-thread]')) el.classList.toggle('is-open', el.dataset.thread === shown.value);
}
watch([threads, shown, html], paint);
onMounted(paint);
watch([html, body], () => { void enhanceMermaid(body.value); }, { flush: 'post' });

function toggle(id: string) {
  shown.value = shown.value === id ? '' : id;
}
function onClick(e: MouseEvent) {
  const target = e.target as HTMLElement;
  const thread = target.closest<HTMLElement>('[data-thread]')?.dataset.thread;
  const to = specTarget(target.closest('a')?.getAttribute('href') ?? '', props.path ?? '', props.archived);
  if (to && !e.metaKey && !e.ctrlKey && !e.shiftKey) {
    e.preventDefault();
    void router.push({ ...link(to.path, props.folder), hash: to.heading ? `#${to.heading}` : '' });
  } else if (thread && !target.closest('a')) {
    shown.value = thread;
    showComments();
  }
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
const drop = () => { selection.value = null; };
onMounted(() => {
  document.addEventListener('selectionchange', onSelection);
  // The button is where the text was, and would stay there.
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
  showComments();
}
function stopWriting() {
  writing.value = null;
  window.getSelection()?.removeAllRanges();
}
function send(text: string) {
  const { path, folder, above } = at.value!;
  const { from, to, lines } = writing.value!;
  return comments.begin('', { folder, path, from: from + above, to: to + above, lines, text });
}
</script>

<template>
  <div ref="host" class="reading" :class="{ 'has-side': wide && side }">
    <div v-if="!(wide && side) && (hasContents || commented)" class="reading__bar">
      <button v-if="hasContents && wide" type="button" class="btn quiet at-edge" @click="beside('contents')">Contents</button>
      <AppMenu
        v-else-if="hasContents" label="Contents" align="start" button-class="btn quiet at-edge"
        :items="headings.map((h) => ({ id: h.id, label: h.text, checked: h.id === current }))" @select="go"
      >Contents</AppMenu>
      <button v-if="commented" type="button" class="btn quiet" :class="{ 'at-edge': !hasContents }" @click="showComments">Comments{{ open ? ` ${open}` : '' }}</button>
    </div>

    <!-- eslint-disable-next-line vue/no-v-html -->
    <div ref="body" class="reading__text prose-content" :class="{ 'is-file': path }" v-html="html" @click="onClick" />

    <aside v-if="wide && side" class="reading__side">
      <div class="reading__top frost">
        <div class="reading__tabs">
          <button v-if="hasContents" type="button" :aria-pressed="side === 'contents'" @click="beside('contents')">Contents</button>
          <button v-if="at" type="button" :aria-pressed="side === 'comments'" @click="beside('comments')">Comments{{ open ? ` ${open}` : '' }}</button>
          <AppSwitch v-if="side === 'comments'" :on="resolvedToo" label="Resolved" title="Show resolved comments" @change="resolvedToo = $event" />
          <button type="button" class="icon-btn sm" title="Hide this column" aria-label="Hide this column" @click="beside('')"><AppIcon name="close" :size="12" /></button>
        </div>
        <SendComments v-if="side === 'comments'" :of="toSend" />
      </div>
      <ContentsList v-if="side === 'contents'" class="reading__contents" :headings="headings" :current="current" @go="go" />
      <template v-else-if="body">
        <p v-if="!threads.length && !writing" class="reading__none">Select some text to comment on it.</p>
        <CommentMargin :root="body" :threads="threads" :open="shown" :writing-at="writing?.from" :note="note" @toggle="toggle">
          <div class="reading__write"><blockquote>{{ writing?.words }}</blockquote><CommentForm label="Write a comment" verb="Comment" undo="Cancel" :send="send" @sent="stopWriting" @undo="stopWriting" /></div>
        </CommentMargin>
      </template>
    </aside>

    <AppDialog v-if="at" :open="commentsOpen && !wide" title="Comments" @close="commentsOpen = false; stopWriting()">
      <div class="reading__list">
        <div v-if="writing" class="reading__write"><blockquote>{{ writing.words }}</blockquote><CommentForm label="Write a comment" verb="Comment" undo="Cancel" :send="send" @sent="stopWriting" @undo="stopWriting" /></div>
        <p v-else-if="!threads.length" class="reading__none">Select some text to comment on it.</p>
        <AppSwitch :on="resolvedToo" label="Show resolved comments" @change="resolvedToo = $event" />
        <CommentCard v-for="t in threads" :key="t.id" about="" row :thread="t.thread" :note="note(t)" :open="shown === t.id" @update:open="toggle(t.id)" />
      </div>
      <template v-if="toSend.length" #foot><SendComments :of="toSend" /></template>
    </AppDialog>

    <Teleport to="body">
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
  gap: 28px;
}
.reading__bar {
  display: flex;
  gap: 6px;
  margin-bottom: 12px;
}
.reading__text {
  min-width: 0;
  overflow-wrap: break-word;
}
.reading__text.is-file {
  font-size: var(--fs-lg);
  line-height: 1.7;
}
.reading__text.is-file :deep(h2) {
  margin: 28px 0 10px;
  font-size: 20px;
}
.reading__text.is-file :deep(h3) {
  margin: 22px 0 8px;
  font-size: var(--fs-lg);
}
.reading__text.is-file :deep(> :first-child) {
  margin-top: 0;
}
.reading__text :deep(:is(h1, h2, h3, h4)) {
  scroll-margin-top: 16px;
}
/* A wide table scrolls by itself, so that the page does not. */
.reading__text :deep(table) {
  display: block;
  width: fit-content;
  max-width: 100%;
  overflow-x: auto;
}
.reading__text :deep([data-thread]) {
  color: inherit;
  background: var(--tint-amber);
  cursor: pointer;
}
.reading__text :deep([data-thread][data-resolved]) {
  background: var(--tint-neutral);
}
.reading__text :deep([data-thread].is-open) {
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
.reading__top > .send-comments {
  padding: 2px 0 6px;
}
.reading__tabs {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 30px;
  white-space: nowrap;
  font-size: var(--fs-sm);
}
.reading__tabs > button:not(.icon-btn, .app-switch) {
  padding: 0;
  border: none;
  background: none;
  color: var(--ink-3);
  font: inherit;
  cursor: pointer;
}
.reading__tabs > button[aria-pressed='true'] {
  color: var(--ink);
}
.reading__tabs .app-switch {
  gap: 6px;
  font-size: var(--fs-sm);
  color: var(--ink-2);
}
.reading__tabs .icon-btn {
  margin-left: auto;
}
.reading__contents {
  position: sticky;
  top: 34px;
  max-height: calc(100dvh - 140px);
  margin-left: -6px;
  overflow-y: auto;
}
.reading__none {
  margin: 4px 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.reading__list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.reading__write {
  padding: 8px 10px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.reading__write blockquote {
  max-height: 80px;
  margin: 0 0 8px;
  overflow: auto;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  overflow-wrap: anywhere;
}
.reading__comment {
  position: fixed;
  z-index: var(--z-layer);
  transform: translateX(-50%);
  box-shadow: var(--sh-pop);
}
</style>
