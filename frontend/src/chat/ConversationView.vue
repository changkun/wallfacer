<script setup lang="ts">
// One chat: what was said in it, what waits, and the field for the next message. The page of a
// project and the window show it. The messages scroll above the field, which stands still. A chat in which nothing was
// said is the field and ways to begin: on the page below the field, and in the window, where the
// field is at the foot from the beginning, above it.
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { filesOf, unsent } from '../attachments/files';
import { useThreadStore } from '../comments/threads';
import { t } from '../i18n';
import { dateTime } from '../lib/format';
import { newTasks } from '../lib/links';
import { vScrollFade as vScrollfade } from '../lib/scrollFade';
import { useNow } from '../lib/useNow';
import { PHONE, useMedia } from '../lib/useSize';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AtFoot from '../ui/AtFoot.vue';
import FileList from '../ui/FileList.vue';
import { useFollowedEnd } from '../ui/followedEnd';
import LoadState from '../ui/LoadState.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import { useGlide } from '../ui/motion';
import { useSpecLink } from '../plan/useSpecLink';
import { useAbout, useSpecNames } from './about';
import AnswerView from './AnswerView.vue';
import ChatComposer from './ChatComposer.vue';
import { useChatStore } from './chats';
import ChatStart from './ChatStart.vue';
import { isNewSpec, useCommands } from './commands';
import { entriesOf, lastChange, type Entry } from './entries';
import { useNewSpecs } from './newSpecs';
import NewSpecs from './NewSpecs.vue';
import { useChatPrefs } from './prefs';
import { proposes, useProposed } from './proposals';
import { chatFiles } from './talks';
import WaitingList from './WaitingList.vue';

const props = withDefaults(defineProps<{
  chat: string;
  /** False while the part of the console that holds it is out of sight. */
  visible?: boolean;
  /** What the field of an empty chat asks. */
  start?: string;
  /** The field of an empty chat is above, as in the middle of a page, and not at its foot. */
  above?: boolean;
}>(), { visible: true });

const chats = useChatStore();
const prefs = useChatPrefs();
const commands = useCommands();
const about = useAbout(() => props.chat);
const { nameOf } = useSpecNames();
const specLink = useSpecLink();
const now = useNow();
const route = useRoute();

const part = Symbol('conversation');
watch(() => [props.chat, props.visible, route.path] as const, () => chats.shows(part, props.visible ? props.chat : null), { immediate: true });
onBeforeUnmount(() => chats.shows(part, null));

useNewSpecs(() => props.chat, () => props.visible);

const talk = computed(() => chats.talk(props.chat));
const entries = computed(() => entriesOf(talk.value.history.data.value ?? [], chats.kept(props.chat).undone));
const model = computed(() => entries.value.find((e) => e.turn?.startedWith)?.turn!.startedWith ?? talk.value.answer?.turn.startedWith ?? '');
const empty = computed(() => !entries.value.length && !talk.value.sent && !talk.value.answer && !chats.waiting(props.chat).length
  && !talk.value.history.error.value && (talk.value.history.data.value !== undefined));

const writing = computed(() => !!chats.kept(props.chat).text || chats.kept(props.chat).files.length > 0);

const proposed = useProposed(() => props.chat, () => entries.value.some((e) => e.turn && proposes(e.turn.answer)));

// --- Going along with what is written ----------------------------------------

// A chat opens at its end and stays there, until the person scrolls up.
const scroller = ref<HTMLElement | null>(null);
const content = ref<HTMLElement | null>(null);
const frame = ref<HTMLElement | null>(null);
const end = useFollowedEnd(() => (empty.value ? null : scroller.value));
const follow = () => nextTick(end.follow);
watch([() => props.chat, () => props.visible], follow);
// Whatever makes the content or its frame larger: a step, a diagram that is drawn, the window, a long message in the field.
let sizes: ResizeObserver | null = null;
watch([scroller, content], () => {
  sizes?.disconnect();
  if (typeof ResizeObserver === 'undefined') return;
  sizes = new ResizeObserver(end.toEnd);
  for (const el of [scroller.value, content.value]) if (el) sizes.observe(el);
}, { flush: 'post', immediate: true });
onBeforeUnmount(() => sizes?.disconnect());

// On the page the field goes to the foot with the first message. On a phone it is there already.
const phone = useMedia(PHONE);
const isAbove = computed(() => empty.value && props.above);
useGlide(frame, 'field', () => String(isAbove.value));

// --- Changes -------------------------------------------------------------------

const change = computed(() => lastChange(entries.value));
const undoing = useAction((id: string) => chats.undo(id, entries.value.map((e) => e.round).filter((r) => r > 0)),
  { failed: t('The changes were not undone.'), done: (what) => what });
/** What a message is about, where it is not the one thing that stands under the field already. */
const contexts = computed(() => {
  const named = entries.value.filter((e) => e.spec && !isNewSpec(e.text));
  return named.length === 1 && named[0].spec === about.spec.value ? [] : named;
});
const last = computed(() => entries.value.at(-1));
const lastSaid = computed(() => entries.value.findLast((e) => e.who === 'person'));
const lastSpec = computed(() => (talk.value.history.data.value ?? []).findLast((m) => m.role === 'user')?.focused_spec ?? '');
const threads = useThreadStore();
const retrying = useAction(async (id: string, { text, files, comments }: Entry) => {
  // They are open again, and go to the same chat.
  if (comments.length) await threads.send(comments);
  else await chats.send(id, { text, files, model: prefs.model, spec: lastSpec.value });
  void follow();
}, { failed: t('The message was not sent.') });

const composer = ref<InstanceType<typeof ChatComposer> | null>(null);
defineExpose({ focus: () => composer.value?.focus() });
</script>

<template>
  <div ref="frame" class="talk" :class="{ 'talk--new': isAbove, 'talk--low': empty && !isAbove }">
    <div v-show="!empty" ref="scroller" v-scrollfade class="talk__scroll">
      <div class="talk__log" :class="{ 'talk__log--low': above }" tabindex="0" role="log" aria-label="Messages">
        <div ref="content" class="talk__line talk__content">
          <LoadState :of="talk.history" failed="The messages could not be loaded.">
            <template v-for="(entry, i) in entries" :key="entry.key">
              <p v-if="entry.who === 'note'" class="talk__note">
                {{ entry.text }} <RouterLink v-if="entry.tasks.length" class="link" :to="newTasks(entry.tasks).to">{{ newTasks(entry.tasks).label }}</RouterLink>
              </p>
              <div v-else-if="entry.who === 'person'" class="talk__said">
                <span v-if="contexts.includes(entry)" class="talk__about">Context: <RouterLink class="link" :to="specLink(entry.spec)">{{ nameOf(entry.spec) }}</RouterLink></span>
                <MarkdownText v-if="entry.text" typed class="talk__message" :title="dateTime(entry.at, now)" :text="commands.said(entry.text)" />
                <FileList class="talk__files" label="Attachments" :files="filesOf(chatFiles(chat), entry.files)" />
              </div>
              <AnswerView
                v-else :turn="entry.turn!" :chat="chat" :proposed="proposed" :model="model" :cut="entries[i + 1]?.who === 'note'" :undone="entry.round > 0 && entry.undone"
                :can-undo="entry.round > 0 && entry.round === change" :busy="undoing.busy() || chats.isAnswering(chat)"
                :can-retry="entry === last && !!lastSaid && !chats.busy"
                @undo="undoing.run(chat)" @retry="retrying.run(chat, lastSaid!)"
              />
              <NewSpecs v-if="entry.newSpecs.length" :specs="entry.newSpecs" />
            </template>
          </LoadState>
          <div v-if="talk.sent" class="talk__said talk__said--new">
            <MarkdownText v-if="talk.sent.text" typed class="talk__message" :text="commands.said(talk.sent.text)" />
            <FileList class="talk__files" label="Attachments" :files="(talk.sent.files ?? []).map(unsent)" />
          </div>
          <AnswerView v-if="talk.answer" :turn="talk.answer.turn" :chat="chat" :proposed="proposed" :live="chats.isAnswering(chat) ? talk.answer : undefined" :stopping="talk.stopping" :model="model" />
          <p v-else-if="talk.sent" class="talk__note talk__note--now"><AppIcon name="spinner" :size="13" /> Sending…</p>
        </div>
      </div>
    </div>
    <AtFoot v-slot="{ there }" :hidden="!visible">
      <div :data-field="phone ? undefined : 'write'" class="talk__foot" :class="there ? 'talk__foot--there' : { 'cover cover--foot': !isAbove }">
        <div :class="{ 'talk__beside scrollfade': !there && !isAbove }">
          <div class="talk__line talk__write">
            <WaitingList :chat="chat" @edit="composer?.focus()" />
            <ChatComposer ref="composer" :chat="chat" :asks="empty ? start : undefined" @sent="follow" />
          </div>
        </div>
      </div>
    </AtFoot>
    <ChatStart
      v-if="empty && !about.task.value" :key="about.spec.value" class="talk__line talk__start" :spec="about.spec.value" :writing="writing"
      @begin="(text) => composer?.start(text)" @send="(text) => composer?.say(text)"
    />
  </div>
</template>

<style scoped>
/* --talk-top is the room for what lies over the upper edge, --talk-size the size of the text,
   --talk-width the most that a line has, --talk-ground what all of it stands on,
   --talk-side the room around the field, of which the scrollbar takes --talk-bar, and
   --talk-inset how much further in the messages stand. */
.talk {
  --side: calc(var(--talk-side, 16px) - var(--talk-bar, 0px));
  --md-size: var(--talk-size, var(--fs-base));
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background: var(--talk-ground, var(--bg));
}
.talk__scroll {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}
/* A new chat scrolls as a whole, where the ways to begin do not fit below the field. */
:is(.talk__scroll, .talk--new) {
  padding-top: var(--talk-top, 0px);
  overflow-y: auto;
  overscroll-behavior-y: contain;
  scrollbar-gutter: stable both-edges;
}
/* The field has the width of the messages, which leave room for a scrollbar. */
.talk__beside {
  overflow: hidden;
  scrollbar-gutter: stable both-edges;
}
@media (max-width: 860px) {
  :is(.talk__scroll, .talk--new, .talk--low) {
    padding-bottom: var(--foot-room);
  }
}
/* One width for the messages, the field and what stands around it. */
.talk__line {
  box-sizing: border-box;
  flex: none;
  width: 100%;
  max-width: var(--talk-width, 760px);
  margin: 0 auto;
  padding: 0 var(--side);
}
.talk__log {
  flex: 1 0 auto;
}
/* What was said last stands at the field, also in a short chat. */
.talk__log--low {
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
}
.talk__log:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
.talk__content {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 16px calc(var(--side) + var(--talk-inset, 0px)) 24px;
}
.talk__foot {
  position: relative;
  flex: none;
}
.talk__write {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-bottom: max(var(--talk-side, 16px), env(safe-area-inset-bottom, 0px));
}
.talk__foot--there {
  position: static;
}
.talk__foot--there > .talk__write {
  padding: 0;
}
/* In a new chat the field has one place, however much is below it. */
.talk--new::before {
  content: "";
  flex: 0 0 22%;
}
.talk--new .talk__foot {
  position: static;
}
.talk--low {
  padding-top: var(--talk-top, 0px);
}
.talk--low::before {
  content: "";
  flex: 1 1 0;
}
.talk--low .talk__foot {
  order: 1;
}
.talk--low > .talk__start {
  flex: 0 1 auto;
  min-height: 0;
  overflow: hidden auto;
  overscroll-behavior-y: contain;
}
/* On a phone the field is at the foot, and ways to begin are where the thumb is. */
@media (max-width: 860px) {
  .talk--new::before {
    content: none;
  }
  .talk--new > .talk__start {
    margin-top: auto;
    padding-inline: 13px;
  }
}
.talk__files {
  justify-content: flex-end;
}
.talk__start {
  animation: fade var(--dur-in) var(--ease-fluid);
}
.talk__start {
  padding: 8px calc(var(--side) + 20px) 8px calc(var(--side) + 1px);
}
.talk__said {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
}
.talk__said--new {
  animation: rise var(--dur-in) var(--ease-fluid);
}
.talk__message {
  max-width: 85%;
  padding: 8px 14px;
  border-radius: var(--r-xl);
  background: var(--bg-active);
  font-size: var(--md-size);
  line-height: 1.5;
}
.talk__about,
.talk__note {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.talk__note {
  margin: 0;
  overflow-wrap: anywhere;
  white-space: pre-line;
}
.talk__note--now {
  display: flex;
  align-items: center;
  gap: 6px;
}
</style>
