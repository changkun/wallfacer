<script setup lang="ts">
// Sends an agent what the host says about work: the checks that failed with the end
// of their logs, and what reviews ask for. The server writes the text.
import { t } from '../i18n';
import { call } from '../stores/call';
import { useAction } from '../ui/action';

/** What the agent is told of, and to whom it goes. */
const props = defineProps<{
  /** To the agent of the task of a pull request, or to a new one that goes on with it. */
  to: 'tell' | 'continue';
  of: { folder: string; number: number };
} | {
  /** To whoever can repair a branch that fails. */
  to: 'repair';
  of: { folder: string };
}>();
const emit = defineEmits<{ told: [] }>();

const DOES = {
  tell: t('Sends the failed checks and the review comments to the agent of the task'),
  continue: t('Starts a new task for the failed checks and the review comments'),
  repair: t('Starts a new task that repairs the branch'),
};

function send() {
  if (props.to === 'repair') return call('POST /shipping/repair', { body: props.of });
  if (props.to === 'continue') return call('POST /shipping/continue', { body: props.of });
  return call('POST /shipping/tell', { body: props.of });
}
const telling = useAction(send, {
  failed: t('The message was not sent.'),
  done: ({ task, works }) => (works ? t('The agent of “{0}” is working on it', task.title) : t('Sent to the agent of “{0}”', task.title)),
});
async function tell() {
  if (await telling.run()) emit('told');
}
</script>

<template>
  <button type="button" class="btn" :disabled="telling.busy()" :title="DOES[to]" @click="tell"><slot /></button>
</template>
