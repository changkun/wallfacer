<script setup lang="ts">
// Where a message is written. The text belongs to the chat: it is still there
// when the person comes back to it.
import { computed, nextTick, ref, watch } from 'vue';
import type { AttachedFile } from '../api/types';
import FilesField from '../attachments/FilesField.vue';
import ModelField from '../models/ModelField.vue';
import { useRulesStore } from '../rules/rules';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import type { Source } from '../ui/markdown/useSuggestions';
import AboutLine from './AboutLine.vue';
import { useAbout } from './about';
import { useChatStore } from './chats';
import { useCommands } from './commands';
import { fileSource } from './mentions';
import { ENTER, MOD_ENTER, useChatPrefs } from './prefs';

const props = defineProps<{ chat: string }>();
const emit = defineEmits<{ sent: [] }>();

const chats = useChatStore();
const rules = useRulesStore();
const prefs = useChatPrefs();
const commands = useCommands();
const about = useAbout(() => props.chat);

const field = ref<InstanceType<typeof FilesField> | null>(null);
const text = computed({
  get: () => chats.kept(props.chat).text,
  set: (to) => chats.keep(props.chat, { text: to }),
});
const files = computed({
  get: () => chats.kept(props.chat).files,
  set: (to) => chats.keep(props.chat, { files: to }),
});
const answering = computed(() => chats.isAnswering(props.chat));

// --- What "/" and "@" offer ----------------------------------------------------

const COMMAND = /^\s*\/([\w-]*)$/;
const commandSource: Source = {
  sign: '/',
  icon: 'slash',
  name: 'Use a command',
  first: true,
  at(all, caret) {
    const word = COMMAND.exec(all.slice(0, caret));
    return word && { query: word[1], from: caret - word[1].length - 1 };
  },
  load: async () => (await commands.all())
    .map((c) => ({ insert: `/${c.name} `, label: `/${c.name}`, hint: c.description })),
  match: (all, query) => all.filter((c) => c.label.slice(1).startsWith(query.toLowerCase())),
  failed: 'The commands could not be loaded.',
};
const SOURCES = [fileSource, commandSource];

// --- Sending -------------------------------------------------------------------

const missing = ref('');
watch([text, files, about.spec, () => props.chat], () => { missing.value = ''; });

const sending = useAction(async (key: string, message: string, given: AttachedFile[]) => {
  const { spec } = about;
  const out = { text: message, files: given, model: prefs.model, spec: spec.value };
  emit('sent');
  about.moved(key, await chats.send(key, out));
}, { failed: 'The message was not sent.', inline: true, key: (key) => key });
watch(() => props.chat, sending.clearError);

function send() {
  const message = text.value.trim();
  if (!message && !files.value.length) return;
  missing.value = field.value?.problem ?? '';
  if (missing.value) return;
  const given = files.value;
  chats.keep(props.chat, { text: '', files: [] });
  void sending.run(props.chat, message, given);
}
const stopping = useAction((id: string) => chats.stop(id), { failed: 'The answer was not stopped.' });

function onKeydown(e: KeyboardEvent) {
  if (e.key !== 'Enter') return;
  const mod = e.metaKey || e.ctrlKey;
  if (!mod && (prefs.sendWith === 'cmd-enter' || e.shiftKey)) return;
  e.preventDefault();
  send();
}

const sendKeys = computed(() => (prefs.sendWith === 'enter' ? ENTER : MOD_ENTER));

defineExpose({
  focus: () => field.value?.focus(),
  /** Begins a message for the person to go on with. */
  start(to: string) {
    text.value = to;
    void nextTick(() => field.value?.focus());
  },
  /** Sends a message that the person has chosen and not written. What they have written stays. */
  say: (message: string) => sending.run(props.chat, message, []),
});
</script>

<template>
  <div class="composer">
    <p v-if="missing || sending.error.value" class="composer__error" role="alert"><AppIcon name="alert" :size="14" /> {{ missing || sending.error.value }}</p>
    <FilesField ref="field" v-model="text" v-model:files="files" :of="chat" label="Message" placeholder="Message the agent…" :rows="1" :sources="SOURCES" @keydown="onKeydown">
      <AboutLine :chat="chat" />
      <ModelField v-model="prefs.model" small :rules="rules.here" class="composer__model" label="Model for the next message" />
      <button
        v-if="answering" type="button" class="icon-btn" aria-label="Stop" title="Stop the answer" :disabled="stopping.busy() || chats.talk(chat).stopping" @click="stopping.run(chat)"
      ><AppIcon name="stop" :size="14" /></button>
      <button type="button" class="icon-btn solid" aria-label="Send" :disabled="!(text.trim() || files.length) || !!field?.problem || sending.busy(chat)" :title="`Send (${sendKeys})`" @click="send"><AppIcon name="send" :size="15" /></button>
    </FilesField>
  </div>
</template>

<style scoped>
.composer {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  container-type: inline-size;
}
.composer__error {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: var(--fs-base);
  color: var(--err-ink);
}
.composer__model {
  flex: none;
  margin-left: auto;
}
</style>
