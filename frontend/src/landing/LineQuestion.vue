<script setup lang="ts">
// Why nothing lands on the branch of a folder, and what gets it going again; nothing
// where work lands. Commits of a person are never moved without a press here.
import { computed } from 'vue';
import { plural } from '../lib/format';
import { useWhileSeen } from '../ui/whileSeen';
import { call } from '../stores/call';
import { useLineQuestions } from './questions';
import { useSync } from './sync';

const props = defineProps<{
  folder: string;
  /** The branch that has its own button to sync beside this. */
  synced?: string;
}>();

const questions = useLineQuestions();
const question = computed(() => questions.inFolder(props.folder));
// The person may have done something about it in the terminal.
const EVERY_MS = 30_000;
useWhileSeen(() => { if (question.value) void questions.answer.reload(); }, EVERY_MS);

const said = computed(() => {
  if (!question.value) return null;
  const { no_answer: silent, branch, here, remote } = question.value;
  if (silent) return { branch, why: 'the remote is unreachable', button: 'Retry', title: silent };
  return {
    branch, why: 'local and remote have diverged', button: branch === props.synced ? '' : 'Sync',
    title: `${plural(here, 'local commit')}, ${plural(remote, 'remote commit')}`,
  };
});
const settle = useSync(async () => {
  try {
    return await call('POST /git/line-questions', { body: { folder: props.folder } });
  } finally {
    await questions.answer.reload();
  }
}, { failed: 'Merging is still paused.' });
</script>

<template>
  <div v-if="said" class="line-question">
    <p>Merging into <strong>{{ said.branch }}</strong> is paused: {{ said.why }}.</p>
    <button v-if="said.button" type="button" class="btn quiet lead" :title="said.title" :disabled="settle.busy()" @click="settle.run()">{{ said.button }}</button>
  </div>
</template>

<style scoped>
.line-question {
  min-width: 0;
  font-size: var(--fs-sm);
  line-height: 1.4;
  color: var(--ink-2);
}
.line-question p {
  margin: 0;
  overflow-wrap: anywhere;
}
.line-question strong {
  font-weight: var(--fw-medium);
  color: var(--ink);
}
</style>
