<script setup lang="ts">
// Why nothing lands on the branch of a folder, and what gets it going again; nothing
// where work lands. Commits of a person are never moved without a press here.
import { computed } from 'vue';
import { ApiError } from '../api/client';
import { plural } from '../lib/format';
import { useWhileSeen } from '../ui/whileSeen';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import { useLineQuestions } from './questions';

const props = defineProps<{ folder: string }>();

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
    branch, button: 'Rebase local commits',
    why: `local and remote have diverged (${plural(here, 'local commit')}, ${plural(remote, 'remote commit')})`,
    title: `Rebase your ${plural(here, 'commit')} onto the remote ${branch}`,
  };
});
/** The error with the names of the files in the way, which the server sends beside its sentence. */
function withFiles(e: unknown): unknown {
  if (!(e instanceof ApiError) || !Array.isArray(e.details.files) || !e.details.files.length) return e;
  return new Error(`${e.message} (${e.details.files.join(', ')})`);
}
const settle = useAction(async () => {
  try {
    await call('POST /git/line-questions', { body: { folder: props.folder } });
  } catch (e) {
    throw withFiles(e);
  } finally {
    await questions.answer.reload();
  }
}, { failed: 'Merging is still paused.' });
</script>

<template>
  <div v-if="said" class="line-question">
    <p>Merging into <strong>{{ said.branch }}</strong> is paused: {{ said.why }}.</p>
    <button type="button" class="btn quiet at-edge" :title="said.title" :disabled="settle.busy()" @click="settle.run()">{{ said.button }}</button>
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
