<script setup lang="ts">
// Why nothing lands on the branch of a folder, and what gets it going again; nothing
// where work lands. Commits of a person are never moved without a press here.
import { computed } from 'vue';
import { t, tn } from '../i18n';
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
  if (silent) return { branch, silent: true, button: t('Retry'), title: silent };
  return {
    branch, silent: false, button: branch === props.synced ? '' : t('Sync'),
    title: [tn(here, '{0} local commit', '{0} local commits'), tn(remote, '{0} remote commit', '{0} remote commits')].join(t(', ')),
  };
});
const settle = useSync(async () => {
  try {
    return await call('POST /git/line-questions', { body: { folder: props.folder } });
  } finally {
    await questions.answer.reload();
  }
}, { failed: t('Merging is still paused.') });
</script>

<template>
  <div v-if="said" class="line-question">
    <p v-if="said.silent">Merging into <strong>{{ said.branch }}</strong> is paused: the remote is unreachable.</p>
    <p v-else>Merging into <strong>{{ said.branch }}</strong> is paused: local and remote have diverged.</p>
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
