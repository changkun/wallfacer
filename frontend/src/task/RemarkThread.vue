<script setup lang="ts">
// What people said to each other about a task, and a field to say something. The slot
// has what can be done with one of the messages.
import { computed, nextTick, ref } from 'vue';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AtFoot from '../ui/AtFoot.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import PersonMark from '../ui/PersonMark.vue';
import SendButton from '../ui/SendButton.vue';
import { hint, matches } from '../ui/shortcuts';
import { useRemarkDraftStore, type Said } from './remarks';

const props = defineProps<{
  task: string;
  said: Said[];
  /** What the field is for, such as “Answer”. */
  label: string;
  placeholder?: string;
  /** Who reads what is written there. */
  readers: string;
  send: (text: string) => Promise<unknown>;
  /** Has the field wait behind a button of this name, where it is not the first thing to do. */
  opener?: string;
}>();
defineSlots<{ default?: (props: { of: Said }) => unknown }>();

const now = useNow();

/** What was said last is what matters. */
const FEW = 5;
const all = ref(false);
const shown = computed(() => (all.value ? props.said : props.said.slice(-FEW)));
const hidden = computed(() => props.said.length - shown.value.length);

const drafts = useRemarkDraftStore();
const text = computed({ get: () => drafts.of(props.task), set: (v) => drafts.write(props.task, v) });
const sending = useAction(async () => {
  const sent = text.value;
  await props.send(sent);
  // Something may have been written meanwhile.
  if (text.value === sent) text.value = '';
}, { failed: 'The message was not sent.', inline: true });
const field = ref<InstanceType<typeof MarkdownField> | null>(null);
// What was begun is there again.
const writes = ref(!props.opener || !!text.value);
async function write() {
  writes.value = true;
  await nextTick();
  field.value?.focus();
}
const problem = computed(() => (text.value.trim() ? '' : 'Enter a message.'));
function onKeydown(e: KeyboardEvent) {
  if (!matches('submit', e) || e.defaultPrevented) return;
  e.preventDefault();
  if (!problem.value) void sending.run();
}
</script>

<template>
  <div class="thread">
    <button v-if="hidden" type="button" class="btn quiet thread__earlier" @click="all = true">Show {{ hidden }} earlier</button>
    <ol v-if="said.length" class="thread__list">
      <li v-for="s in shown" :key="s.id" :class="{ thread__event: s.event }">
        <template v-if="s.event">{{ s.name }} {{ s.text }} <time :title="dateTime(s.sent, now)">{{ ago(s.sent, now) }}</time></template>
        <template v-else>
          <PersonMark :name="s.portrait ?? s.name" :picture="s.picture" :size="20" />
          <div class="thread__said">
            <p class="thread__who">
              <strong>{{ s.name }}</strong>
              <time :title="dateTime(s.sent, now)">{{ ago(s.sent, now) }}</time>
              <span v-if="s.fresh" class="thread__new">New</span>
            </p>
            <MarkdownText typed :text="s.text" />
            <slot :of="s" />
          </div>
        </template>
      </li>
    </ol>
    <button v-if="!writes" type="button" class="btn quiet lead thread__write" :title="readers" @click="write">{{ opener }}</button>
    <AtFoot v-else v-slot="{ there }" :about="readers" :leave="opener && 'Cancel'" @leave="writes = false">
      <div class="thread__field" @keydown="onKeydown">
        <MarkdownField ref="field" v-model="text" :rows="2" :label="label" :placeholder="placeholder">
          <SendButton class="thread__send" label="Send" :disabled="!!problem" :busy="sending.busy()" :title="problem || hint('submit')" @click="sending.run()">
            <AppIcon name="send" :size="12" /> {{ sending.busy() ? 'Sending…' : 'Send' }}
          </SendButton>
        </MarkdownField>
        <p v-if="sending.error.value" class="thread__error" role="alert">{{ sending.error.value }}</p>
        <p v-else-if="!there" class="thread__readers">{{ readers }}</p>
      </div>
    </AtFoot>
  </div>
</template>

<style scoped>
.thread {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.thread__earlier {
  align-self: flex-start;
  margin-left: 20px;
}
.thread__write {
  align-self: flex-start;
}
.thread__field {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.thread__list {
  display: flex;
  flex-direction: column;
  gap: 14px;
  margin: 0 0 6px;
  padding: 0;
  list-style: none;
}
.thread__list > li {
  display: flex;
  gap: 10px;
}
/* On the line of the names, because it says the same about somebody. */
.thread__list > .thread__event {
  gap: 6px;
  margin: -4px 0;
  padding-left: 30px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.thread__said {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
}
.thread__who {
  display: flex;
  align-items: baseline;
  gap: 8px;
  margin: 0;
  line-height: 20px;
}
.thread__who > strong {
  font-weight: var(--fw-medium);
}
.thread__who > time,
.thread__readers,
.thread__error {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.thread__new {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--warn-ink);
}
.thread__send {
  margin-left: auto;
}
.thread__readers,
.thread__error {
  margin: 0;
}
.thread__error {
  color: var(--err-ink);
}
</style>
