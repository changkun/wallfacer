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
import SendButton from '../ui/SendButton.vue';
import type { MenuItem } from '../ui/AppMenu.vue';
import UnderField from '../ui/markdown/UnderField.vue';
import { useUsed } from '../ui/used';
import { firstWord, type Source } from '../ui/markdown/useSuggestions';
import { useAbout } from './about';
import SubjectLine from './SubjectLine.vue';
import SpecPicker from './SpecPicker.vue';
import { SUBJECT_ICON, useSubjectStore, withSubject, type Subject } from './subject';
import { useChatStore } from './chats';
import type { Begun } from './chatWindow';
import { isNewSpec, NEW_SPEC, useCommands, wordsOf } from './commands';
import { fileSource } from './mentions';
import { ENTER, MOD_ENTER, useChatPrefs } from './prefs';

const props = defineProps<{
  chat: string;
  /** What the field asks while nothing is in it. */
  asks?: string;
}>();
const emit = defineEmits<{ sent: [] }>();

const chats = useChatStore();
const rules = useRulesStore();
const prefs = useChatPrefs();
const commands = useCommands();
const about = useAbout(() => props.chat);
const subject = useSubjectStore();

const field = ref<InstanceType<typeof FilesField> | null>(null);
const message = computed(() => chats.kept(props.chat).text);
const newSpec = computed(() => isNewSpec(message.value));
/** What the person writes. That it is for a new spec is a label beside it. */
const text = computed({
  get: () => wordsOf(message.value),
  set: (to) => chats.keep(props.chat, { text: newSpec.value ? NEW_SPEC + to : to }),
});
const files = computed({
  get: () => chats.kept(props.chat).files,
  set: (to) => chats.keep(props.chat, { files: to }),
});
// What is written stays about the same, whatever the page shows meanwhile.
const written = computed(() => !!message.value.trim() || files.value.length > 0);
watch([() => props.chat, written], () => {
  chats.keep(props.chat, { writtenFor: written.value ? about.spec.value : null });
}, { immediate: true });
const answering = computed(() => chats.isAnswering(props.chat));

// --- What "/" and "@" offer ----------------------------------------------------

const commandSource: Source = {
  ...firstWord,
  name: 'Command',
  load: async () => (await commands.fitting({ spec: about.spec.value, task: !!about.task.value }))
    .map((c) => ({ insert: `/${c.name} `, label: `/${c.name}`, hint: c.description })),
  failed: 'The commands could not be loaded.',
};
const sources = computed(() => (newSpec.value ? [fileSource] : [fileSource, commandSource]));

// --- What goes with it beside files ----------------------------------------------

const root = ref<HTMLElement | null>(null);
const findSpec = ref(false);
const more = computed(() => {
  const all: MenuItem<'page' | 'spec'>[] = [];
  const { here, attached } = subject;
  if (here && !attached) all.push({ id: 'page', label: `This ${here.kind}`, icon: SUBJECT_ICON[here.kind] });
  if (!newSpec.value && about.choices.value.length) all.push({ id: 'spec', label: 'Spec…', icon: 'plan' });
  return all;
});
function attach(what: string) {
  if (what === 'spec') findSpec.value = true;
  else subject.attach();
}

// At the foot of a phone the model is there while somebody writes, as the buttons of the field
// are, and the field does not become smaller while the model is chosen.
const { used, onFocusout } = useUsed(() => [root.value]);
function onFocusin(e: FocusEvent) {
  if (e.target === field.value?.element()) used.value = true;
}

// --- Sending -------------------------------------------------------------------

const missing = ref('');
watch([text, files, about.spec, () => props.chat], () => { missing.value = ''; });

/** Takes what is attached into the message. Without it the message is not sent, and is in the field again. */
async function complete(key: string, message: Begun, attached: Subject | null) {
  if (!attached) return message;
  try {
    return await withSubject(message, attached);
  } catch (e) {
    chats.giveBack(key, message);
    subject.attach();
    throw e;
  }
}
const sending = useAction(async (key: string, said: string, given: AttachedFile[], attached: Subject | null = null) => {
  // Read now: with the field empty the next message is about what the page shows.
  const spec = isNewSpec(said) ? '' : about.spec.value;
  const out = { ...await complete(key, { text: said, files: given }, attached), model: prefs.model, spec };
  emit('sent');
  about.moved(key, await chats.send(key, out));
}, { failed: 'The message was not sent.', inline: true, key: (key) => key });
watch(() => props.chat, sending.clearError);

/** A new spec needs words of the person, whatever goes with them. */
const something = computed(() => !!text.value.trim() || (!newSpec.value && (files.value.length > 0 || !!subject.attached)));
function send() {
  if (!something.value) return;
  const { attached } = subject;
  const said = message.value.trim();
  missing.value = field.value?.problem ?? '';
  if (missing.value) return;
  const given = files.value;
  chats.keep(props.chat, { text: '', files: [] });
  subject.detach();
  void sending.run(props.chat, said, given, attached);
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
    chats.keep(props.chat, { text: to });
    void nextTick(() => field.value?.focus());
  },
  /** Sends a message that the person has chosen and not written. What they have written stays. */
  say: (said: string) => sending.run(props.chat, said, []),
});
</script>

<template>
  <div ref="root" class="composer" @focusin="onFocusin" @focusout="onFocusout">
    <p v-if="missing || sending.error.value" class="composer__error" role="alert"><AppIcon name="alert" :size="14" /> {{ missing || sending.error.value }}</p>
    <FilesField ref="field" v-model="text" v-model:files="files" :of="chat" :used="used" label="Message" :placeholder="newSpec ? 'What should be built?' : asks || 'Message the agent…'" :sources="sources" :more="more" @attach="attach" @keydown="onKeydown">
      <!-- While nothing is written it takes the place of the button that sends. -->
      <button
        v-if="answering" type="button" class="icon-btn" :class="{ 'solid send-button': !something }" aria-label="Stop" title="Stop the answer"
        :disabled="stopping.busy() || chats.talk(chat).stopping" @click="stopping.run(chat)"
      ><AppIcon name="stop" :size="14" /></button>
      <SendButton v-if="!answering || something" label="Send" :title="`Send (${sendKeys})`" :disabled="!something || !!field?.problem" :busy="sending.busy(chat)" @click="send" />
    </FilesField>
    <UnderField class="composer__under">
      <ModelField v-if="!field?.resting" v-model="prefs.model" :rules="rules.here" class="composer__model" label="Model" />
      <SubjectLine :chat="chat" :new-spec="newSpec" @old="chats.keep(chat, { text })" />
    </UnderField>
    <SpecPicker v-model:open="findSpec" :specs="about.choices.value" :current="about.spec.value" :anchor="root" @choose="about.choose" />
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
/* The logo stands below the mark of what can be added, and the names below the text. Without the
   logo, the names begin where it stood. */
.composer__under {
  margin-top: -2px;
  gap: 0 8px;
}
.composer__model {
  flex: none;
  margin-left: -7px;
}
@media (max-width: 860px) {
  .composer__under {
    margin-top: -6px;
    gap: 0 2px;
  }
  .composer__model {
    margin-left: -15px;
  }
}
</style>
