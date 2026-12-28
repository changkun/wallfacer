<script setup lang="ts">
// Makes an agent: the person says what it should be good at, and an agent writes the first
// draft of it. Or they fill in the form themselves.
import { ref, shallowRef } from 'vue';
import { api, ApiError } from '../api/client';
import type { AgentDraft, AnswerProblem } from '../api/types.gen';
import { ANSWER_PROBLEM } from '../lib/labels';
import { inWorkspace } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import PageFrame from '../ui/PageFrame.vue';
import { drafted, newAgent, type AgentForm } from './agentForm';
import AgentEditor from './AgentEditor.vue';

defineProps<{ taken: ReadonlySet<string> }>();
const emit = defineEmits<{ saved: [slug: string] }>();

const purpose = ref('');
const start = shallowRef<AgentForm | null>(null);

const writing = useAction(async () => {
  try {
    start.value = drafted(await api<AgentDraft>('POST', inWorkspace('/agents/draft'), { purpose: purpose.value.trim() }));
  } catch (e) {
    const why = e instanceof ApiError && ANSWER_PROBLEM[e.details.problem as AnswerProblem];
    throw why ? new Error(why) : e;
  }
}, { failed: 'The agent was not written.', inline: true });
const byHand = () => { start.value = { ...newAgent(), prompt: purpose.value.trim() }; };
</script>

<template>
  <AgentEditor v-if="start" :start="start" :taken="taken" @saved="emit('saved', $event)" />
  <PageFrame v-else title="New agent">
    <MarkdownField v-model="purpose" :rows="4" label="What it should be good at" placeholder="What should it be good at? For example: finds input that a change does not check" />
    <p v-if="writing.error.value" class="new-agent__error" role="alert">{{ writing.error.value }}</p>
    <div class="new-agent__ways">
      <button type="button" class="btn" :disabled="!purpose.trim() || writing.busy()" @click="writing.run()">
        {{ writing.busy() ? 'Writing…' : 'Write it for me' }}
      </button>
      <button type="button" class="btn quiet" :disabled="writing.busy()" @click="byHand">Fill it in myself</button>
    </div>
  </PageFrame>
</template>

<style scoped>
.new-agent__error {
  margin: 12px 0 0;
  font-size: var(--fs-base);
  color: var(--err-ink);
}
.new-agent__ways {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 12px;
}
</style>
