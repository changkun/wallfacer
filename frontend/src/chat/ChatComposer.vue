<script setup lang="ts">
// Where a message is written. The text belongs to the chat: it is still there
// when the person comes back to it.
import { computed, nextTick, onMounted, ref, useId, watch } from 'vue';
import { api } from '../api/client';
import type { ChatCommand } from '../api/types';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import AppSelect from '../ui/AppSelect.vue';
import { isComposing } from '../ui/composing';
import { usePlace } from '../ui/place';
import { isMac } from '../ui/shortcuts';
import AboutLine from './AboutLine.vue';
import { useAbout } from './about';
import { useChatStore } from './chats';
import { useChatPrefs, type SendWith } from './prefs';
import { fileSource } from './useMentions';
import { useSuggestions, type Source } from './useSuggestions';

const props = defineProps<{ chat: string }>();
const emit = defineEmits<{ sent: [] }>();

const chats = useChatStore();
const prefs = useChatPrefs();
const about = useAbout(() => props.chat);

const field = ref<HTMLTextAreaElement | null>(null);
const text = computed({
  get: () => chats.kept(props.chat).text,
  set: (to) => chats.keep(props.chat, { text: to }),
});
const answering = computed(() => chats.isAnswering(props.chat));

function grow() {
  const el = field.value;
  if (!el) return;
  el.style.height = 'auto';
  el.style.height = `${el.scrollHeight}px`;
}
watch([text, () => props.chat], () => void nextTick(grow));
onMounted(grow);

// --- The menus for "/" and "@" -----------------------------------------------

const COMMAND = /^\s*\/([\w-]*)$/;
const commandSource: Source = {
  at(all, caret) {
    const word = COMMAND.exec(all.slice(0, caret));
    return word && { query: word[1], from: caret - word[1].length - 1 };
  },
  load: async () => (await api<ChatCommand[] | null>('GET', '/api/agent/commands') ?? [])
    .map((c) => ({ insert: `/${c.name} `, label: `/${c.name}`, hint: c.description })),
  match: (all, query) => all.filter((c) => c.label.slice(1).startsWith(query.toLowerCase())),
  failed: 'The commands could not be loaded.',
};
const menu = useSuggestions([commandSource, fileSource], (to) => { text.value = to; });
const list = ref<HTMLElement | null>(null);
const listId = useId();
const place = usePlace(field, list, () => menu.open.value, { matchWidth: true });
watch(menu.activeIndex, async (i) => {
  await nextTick();
  list.value?.children[i]?.scrollIntoView({ block: 'nearest' });
});

/** Puts a sign at the cursor, as if it were typed. */
async function type(sign: '/' | '@') {
  const el = field.value!;
  const at = sign === '/' ? 0 : el.selectionStart;
  const before = text.value.slice(0, at);
  const put = at > 0 && !/\s$/.test(before) ? ` ${sign}` : sign;
  text.value = before + put + text.value.slice(at);
  await nextTick();
  el.focus();
  el.setSelectionRange(at + put.length, at + put.length);
  void menu.onInput(el);
}

// --- Sending -------------------------------------------------------------------

const missing = ref('');
watch([text, about.spec, () => props.chat], () => { missing.value = ''; });

const sending = useAction(async (key: string, message: string) => {
  const { spec } = about;
  const out = { text: message, harness: prefs.harness, spec: spec.value };
  chats.keep(key, { text: '' });
  emit('sent');
  about.moved(key, await chats.send(key, out));
}, { failed: 'The message was not sent.', inline: true, key: (key) => key });
watch(() => props.chat, sending.clearError);

function send() {
  const message = text.value.trim();
  if (!message) return;
  // Every command but /create works on a spec.
  const command = /^\/([\w-]+)/.exec(message)?.[1];
  if (command && command !== 'create' && !about.spec.value && !about.task.value) {
    missing.value = about.choices.value.length > 1
      ? `/${command} works on a spec. Choose it under “About”, then send.`
      : `/${command} works on a spec, and this workspace has none. /create writes one.`;
    return;
  }
  void sending.run(props.chat, message);
}
const stopping = useAction((id: string) => chats.stop(id), { failed: 'The answer was not stopped.' });

function onKeydown(e: KeyboardEvent) {
  if (isComposing(e) || menu.onKeydown(e, field.value!) || e.key !== 'Enter') return;
  const mod = e.metaKey || e.ctrlKey;
  if (!mod && (prefs.sendWith === 'cmd-enter' || e.shiftKey)) return;
  e.preventDefault();
  send();
}

const mod = isMac() ? '⌘↩' : 'Ctrl+Enter';
const enter = isMac() ? '↩' : 'Enter';
const sendKeys = computed(() => (prefs.sendWith === 'enter' ? enter : mod));
const ways = computed<MenuItem<SendWith>[]>(() => [
  { id: 'enter', label: `Send with ${enter}`, hint: `Shift+${enter} begins a new line`, checked: prefs.sendWith === 'enter' },
  { id: 'cmd-enter', label: `Send with ${mod}`, hint: `${enter} begins a new line`, checked: prefs.sendWith === 'cmd-enter' },
]);

defineExpose({
  focus: () => field.value?.focus(),
  /** Begins a message for the person to go on with. */
  start(to: string) {
    text.value = to;
    void nextTick(() => { field.value?.focus(); field.value?.setSelectionRange(to.length, to.length); });
  },
});
</script>

<template>
  <div class="composer">
    <AboutLine :chat="chat" />
    <p v-if="missing || sending.error.value" class="composer__error" role="alert"><AppIcon name="alert" :size="14" /> {{ missing || sending.error.value }}</p>
    <div class="composer__box">
      <textarea
        ref="field" v-model="text" class="composer__text" rows="1" aria-label="Message" placeholder="Message the agent…"
        :aria-controls="menu.open.value ? listId : undefined" @input="menu.onInput(field!)" @keydown="onKeydown" @blur="menu.close()"
      />
      <div class="composer__bar">
        <button type="button" class="icon-btn sm composer__sign" aria-label="Commands (/)" title="Commands (/)" @mousedown.prevent @click="type('/')">/</button>
        <button type="button" class="icon-btn sm composer__sign" aria-label="Name a file (@)" title="Name a file (@)" @mousedown.prevent @click="type('@')">@</button>
        <span class="composer__space" />
        <AppSelect v-model="prefs.harness" small class="composer__harness" :options="prefs.harnesses" aria-label="Harness for the next message" />
        <button
          v-if="answering" type="button" class="btn sm ghost" :disabled="stopping.busy() || chats.talk(chat).stopping" @click="stopping.run(chat)"
        ><AppIcon name="stop" :size="12" /> Stop</button>
        <AppMenu :items="ways" label="How to send" icon="keyboard" button-class="icon-btn sm" @select="(way) => { prefs.sendWith = way; }" />
        <button type="button" class="btn sm" :disabled="!text.trim() || sending.busy(chat)" :title="`Send (${sendKeys})`" @click="send">
          <AppIcon name="send" :size="12" /> Send
        </button>
      </div>
    </div>
    <Teleport to="body">
      <ul v-if="menu.open.value" :id="listId" ref="list" class="suggestions" role="listbox" aria-label="Suggestions" :style="place">
        <li v-if="menu.error.value" class="suggestions__error" role="alert">{{ menu.error.value }}</li>
        <template v-else>
          <li
            v-for="(item, i) in menu.items.value" :key="item.insert" role="option" :class="{ at: i === menu.activeIndex.value }"
            :aria-selected="i === menu.activeIndex.value" @mousedown.prevent="menu.choose(field!, item)" @pointermove="menu.activeIndex.value = i"
          ><b>{{ item.label }}</b> <span>{{ item.hint }}</span></li>
        </template>
      </ul>
    </Teleport>
  </div>
</template>

<style scoped>
.composer {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}
.composer__error {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: var(--fs-base);
  color: var(--err-ink);
}
.composer__box {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.composer__box:focus-within {
  border-color: var(--ink-4);
}
.composer__text {
  overscroll-behavior-y: contain;
  max-height: 200px;
  padding: 4px 6px;
  overflow-y: auto;
  border: none;
  outline: none;
  resize: none;
  background: none;
  font: inherit;
  font-size: var(--fs-md);
  line-height: 1.5;
  color: var(--ink);
}
.composer__text::placeholder {
  color: var(--ink-4);
}
.composer__bar {
  display: flex;
  align-items: center;
  gap: 4px;
}
.composer__sign {
  font-size: var(--fs-md);
}
.composer__space {
  flex: 1;
}
.composer__harness {
  min-width: 0;
}
.suggestions {
  z-index: var(--z-layer);
  margin: 0;
  padding: 4px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  list-style: none;
  background: var(--bg-card);
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  box-shadow: var(--sh-pop);
}
.suggestions > li {
  display: flex;
  gap: 10px;
  padding: 6px 10px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  cursor: pointer;
}
.suggestions > li.at {
  background: var(--bg-sunk);
}
.suggestions b {
  flex: none;
  max-width: 50%;
  overflow: hidden;
  font-weight: var(--fw-medium);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.suggestions span {
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.suggestions > .suggestions__error {
  color: var(--err-ink);
  cursor: default;
}
</style>
