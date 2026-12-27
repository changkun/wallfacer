<script setup lang="ts">
// Gives comments on files to an agent. They go to whoever works on them already, or to a new
// one, if the person says so.
import { computed, ref } from 'vue';
import type { CommentReceiver } from '../api/types.gen';
import { plural } from '../lib/format';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import { useThreadStore, type Thread } from './threads';

const props = defineProps<{ of: Thread[] }>();

const threads = useThreadStore();
const receivers = computed(() => {
  const all = new Map<string, CommentReceiver>();
  for (const { receiver } of props.of) if (receiver) all.set(receiver.id, receiver);
  return [...all.values()];
});
const aNew = computed(() => `a new ${receivers.value[0]?.kind ?? 'task'}`);
const known = computed(() => receivers.value.some((r) => r.id));
const whom = computed(() => receivers.value.map((r) => (r.id ? `“${r.name}”` : aNew.value)).join(', '));

const to = ref<'known' | 'new'>('known');
const sending = useAction(() => threads.send(props.of.map((t) => t.id), known.value && to.value === 'new'), { failed: 'The comments were not sent.' });
async function send() {
  if (await sending.run()) to.value = 'known';
}
</script>

<template>
  <div v-if="of.length" class="send-comments">
    <button type="button" class="btn sm" :disabled="sending.busy()" @click="send">Send {{ plural(of.length, 'comment') }}</button>
    <span>to</span>
    <AppSelect v-if="known" v-model="to" small aria-label="Who gets the comments" :options="[{ value: 'known', label: whom }, { value: 'new', label: aNew }]" />
    <span v-else>{{ aNew }}</span>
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
.send-comments > .btn {
  flex: none;
}
</style>
