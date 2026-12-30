<script setup lang="ts">
// Gives comments on files to an agent. They go to whoever works on them already, or to a new
// one, if the person says so.
import { computed, ref } from 'vue';
import type { CommentReceiver } from '../api/types.gen';
import { t } from '../i18n';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import { useIsAtFoot } from '../ui/foot';
import { useThreadStore, type Thread } from './threads';

const props = defineProps<{ of: Thread[]; /** What is around it has the word "comments". */ short?: boolean }>();
const isAtFoot = useIsAtFoot();

const threads = useThreadStore();
const receivers = computed(() => {
  const all = new Map<string, CommentReceiver>();
  for (const { receiver } of props.of) if (receiver) all.set(receiver.id, receiver);
  return [...all.values()];
});
const isChat = computed(() => receivers.value[0]?.kind === 'chat');
const aNew = computed(() => (isChat.value ? t('a new chat') : t('a new task')));
const known = computed(() => receivers.value.some((r) => r.id));
const whom = computed(() => receivers.value.map((r) => (r.id ? `“${r.name}”` : aNew.value)).join(t(', ')));

const to = ref<'known' | 'new'>('known');
const sending = useAction(() => threads.send(props.of.map(({ id }) => id), known.value && to.value === 'new'), { failed: t('The comments were not sent.') });
async function send() {
  if (await sending.run()) to.value = 'known';
}
</script>

<template>
  <div v-if="of.length" class="send-comments">
    <button
      type="button" class="btn" :class="{ sm: !isAtFoot }" :aria-label="tn(of.length, 'Send {0} comment', 'Send {0} comments')" :title="known ? undefined : isChat ? t('To a new chat') : t('To a new task')" :disabled="sending.busy()" @click="send"
    >{{ short ? t('Send {0}', of.length) : tn(of.length, 'Send {0} comment', 'Send {0} comments') }}</button>
    <template v-if="known">
      <span>{{ t('to', { as: 'receiver' }) }}</span>
      <AppSelect v-model="to" small aria-label="Send to" :options="[{ value: 'known', label: whom }, { value: 'new', label: aNew }]" />
    </template>
  </div>
</template>

<style scoped>
.send-comments {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
/* The name of a task is as long as it likes, and gives way. */
.send-comments > .btn {
  flex: none;
}
.send-comments > :last-child:not(.btn) {
  min-width: 0;
}
</style>
