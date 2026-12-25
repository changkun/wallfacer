<script setup lang="ts">
// One chat: what was said in it, what waits, and the field for the next
// message. The Chat page, the window and the start page of Plan show it. A chat
// in which nothing was said begins with the slot "start" and the field below it.
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { dateTime } from '../lib/format';
import { vScrollFade as vScrollfade } from '../lib/scrollFade';
import { useNow } from '../lib/useNow';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useSpecNames } from './about';
import AnswerView from './AnswerView.vue';
import ChatComposer from './ChatComposer.vue';
import { useChatStore } from './chats';
import { entriesOf, lastChange } from './entries';
import { useChatPrefs } from './prefs';
import WaitingList from './WaitingList.vue';

const props = withDefaults(defineProps<{
  chat: string;
  /** False while the part of the console that holds it is out of sight. */
  visible?: boolean;
}>(), { visible: true });
defineSlots<{ start?: (props: { begin: (text: string) => void }) => unknown }>();

const chats = useChatStore();
const prefs = useChatPrefs();
const { nameOf } = useSpecNames();
const now = useNow();
const route = useRoute();

const part = Symbol('conversation');
watch(() => [props.chat, props.visible, route.path] as const, () => chats.shows(part, props.visible ? props.chat : null), { immediate: true });
onBeforeUnmount(() => chats.shows(part, null));

const talk = computed(() => chats.talk(props.chat));
const entries = computed(() => entriesOf(talk.value.history.data.value ?? [], chats.kept(props.chat).undone));
const model = computed(() => entries.value.find((e) => e.turn?.startedWith)?.turn!.startedWith ?? talk.value.answer?.turn.startedWith ?? '');
const empty = computed(() => !entries.value.length && !talk.value.sent && !talk.value.answer && !chats.kept(props.chat).waiting.length
  && !talk.value.history.error.value && (talk.value.history.data.value !== undefined));

// --- Going along with what is written ----------------------------------------

// A chat opens at its end and stays there, until the person scrolls back.
const scroller = ref<HTMLElement | null>(null);
const content = ref<HTMLElement | null>(null);
let atEnd = true;
function onScroll() {
  const el = scroller.value;
  if (el) atEnd = el.scrollHeight - el.scrollTop - el.clientHeight < 48;
}
function toEnd() {
  if (atEnd && scroller.value) scroller.value.scrollTop = scroller.value.scrollHeight;
}
function follow() { atEnd = true; void nextTick(toEnd); }
watch([() => props.chat, () => props.visible], follow);
// Whatever makes the content or its frame larger: a step, a diagram that is drawn, the window.
let sizes: ResizeObserver | null = null;
watch([scroller, content], () => {
  sizes?.disconnect();
  if (typeof ResizeObserver === 'undefined') return;
  sizes = new ResizeObserver(toEnd);
  for (const el of [scroller.value, content.value]) if (el) sizes.observe(el);
}, { flush: 'post', immediate: true });
onBeforeUnmount(() => sizes?.disconnect());

// --- Changes -------------------------------------------------------------------

const change = computed(() => lastChange(entries.value));
const undoing = useAction((id: string) => chats.undo(id, entries.value.map((e) => e.round).filter((r) => r > 0)),
  { failed: 'The changes were not undone.', done: (what) => what });
// The server undoes a change and says that edits of the person are in the stash; that is not a failure to undo.
const last = computed(() => entries.value.at(-1));
const lastSaid = computed(() => entries.value.findLast((e) => e.who === 'person'));
const lastSpec = computed(() => (talk.value.history.data.value ?? []).findLast((m) => m.role === 'user')?.focused_spec ?? '');
const retrying = useAction((id: string, text: string) => chats.send(id, { text, harness: prefs.harness, spec: lastSpec.value }).then(follow),
  { failed: 'The message was not sent.' });

const composer = ref<InstanceType<typeof ChatComposer> | null>(null);
const begin = (text: string) => composer.value?.start(text);
defineExpose({ focus: () => composer.value?.focus() });
</script>

<template>
  <div class="talk" :class="{ 'talk--empty': empty }">
    <div v-show="!empty" ref="scroller" v-scrollfade class="talk__scroll" tabindex="0" role="log" aria-label="Messages" @scroll.passive="onScroll">
      <div ref="content" class="talk__content">
        <LoadState :of="talk.history" failed="The messages could not be loaded.">
          <template v-for="entry in entries" :key="entry.key">
            <p v-if="entry.who === 'note'" class="talk__note">{{ entry.text }}</p>
            <div v-else-if="entry.who === 'person'" class="talk__said">
              <span v-if="entry.spec" class="talk__about">About “{{ nameOf(entry.spec) }}”</span>
              <div class="talk__message" :title="dateTime(entry.at, now)">{{ entry.text }}</div>
            </div>
            <AnswerView
              v-else :turn="entry.turn!" :model="model" :undone="entry.round > 0 && entry.undone"
              :can-undo="entry.round > 0 && entry.round === change" :busy="undoing.busy() || chats.isAnswering(chat)"
              :can-retry="entry === last && !!lastSaid && !chats.busy"
              @undo="undoing.run(chat)" @retry="retrying.run(chat, lastSaid!.text)"
            />
          </template>
        </LoadState>
        <div v-if="talk.sent" class="talk__said"><div class="talk__message">{{ talk.sent.text }}</div></div>
        <AnswerView v-if="talk.answer" :turn="talk.answer.turn" :live="chats.isAnswering(chat) ? talk.answer : undefined" :stopping="talk.stopping" :model="model" />
        <p v-else-if="talk.sent" class="talk__note"><AppIcon name="spinner" :size="13" /> Sending…</p>
      </div>
    </div>
    <div v-if="empty" class="talk__start"><slot name="start" :begin="begin" /></div>
    <div class="talk__foot">
      <WaitingList :chat="chat" />
      <ChatComposer ref="composer" :chat="chat" @sent="follow" />
    </div>
    <div v-if="empty" class="talk__rest" />
  </div>
</template>

<style scoped>
.talk {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}
.talk__scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  scrollbar-gutter: stable both-edges;
}
.talk__scroll:focus-visible {
  outline: 2px solid var(--accent-line);
  outline-offset: -2px;
}
.talk__content,
.talk__start,
.talk__foot {
  box-sizing: border-box;
  width: 100%;
  max-width: 760px;
  margin: 0 auto;
  padding: 0 var(--talk-side, 16px);
}
.talk__content {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding-block: 16px;
}
.talk__foot {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-bottom: var(--talk-side, 16px);
}
.talk__start {
  flex: 0 1 auto;
  min-height: 0;
  margin-top: auto;
  overflow-y: auto;
}
/* The field stands a little above the middle. */
.talk__rest {
  flex: 1.2 1 0;
}
.talk--empty > .talk__start {
  flex: 1 1 0;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
}
.talk__said {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
}
.talk__message {
  max-width: 85%;
  padding: 8px 14px;
  border-radius: var(--r-xl);
  background: var(--bg-sunk);
  font-size: var(--fs-md);
  line-height: 1.5;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
.talk__about,
.talk__note {
  font-size: 12px;
  color: var(--ink-3);
}
.talk__note {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0;
}
</style>
