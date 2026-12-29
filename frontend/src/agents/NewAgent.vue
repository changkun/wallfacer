<script setup lang="ts">
// Makes an agent: the person says what it should be good at, and an agent writes the first
// draft of it. Or they begin with a template, or with an empty form.
import { ref, shallowRef } from 'vue';
import { ApiError } from '../api/client';
import type { AnswerProblem } from '../api/types.gen';
import { ANSWER_PROBLEM } from '../lib/labels';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import PageFrame from '../ui/PageFrame.vue';
import { drafted, newAgent, type AgentForm } from './agentForm';
import AgentEditor from './AgentEditor.vue';
import TemplateList from './TemplateList.vue';
import { formOfTemplate, type Template } from './templates';

const props = defineProps<{ taken: ReadonlySet<string>; template?: Template }>();
const emit = defineEmits<{ saved: [slug: string] }>();

const purpose = ref('');
/** What the form begins with has the words of the person in it, or of the agent that wrote for them. */
const written = ref(false);
const start = shallowRef<AgentForm | null>(props.template ? formOfTemplate(props.template) : null);

const writing = useAction(async () => {
  try {
    start.value = drafted(await call('POST /agents/draft', { body: { purpose: purpose.value.trim() } }));
    written.value = true;
  } catch (e) {
    const why = e instanceof ApiError && ANSWER_PROBLEM[e.details.problem as AnswerProblem];
    throw why ? new Error(why) : e;
  }
}, { failed: 'The agent was not generated.', inline: true });
function byHand() {
  start.value = { ...newAgent(), prompt: purpose.value.trim() };
  written.value = !!start.value.prompt;
}
</script>

<template>
  <AgentEditor v-if="start" :start="start" :written="written" :taken="taken" @saved="emit('saved', $event)" />
  <PageFrame v-else title="New agent" width="full">
    <div class="new-agent">
      <h2 class="new-agent__label">Purpose</h2>
      <MarkdownField v-model="purpose" quiet :rows="4" label="Purpose" placeholder="Finds input that is not validated" />
      <p v-if="writing.error.value" class="new-agent__error" role="alert">{{ writing.error.value }}</p>
      <div class="new-agent__ways">
        <button type="button" class="btn" :disabled="!purpose.trim() || writing.busy()" @click="writing.run()">
          {{ writing.busy() ? 'Generating…' : 'Generate' }}
        </button>
        <button type="button" class="btn quiet" :disabled="writing.busy()" aria-label="Blank agent" @click="byHand">Blank</button>
      </div>
      <TemplateList class="new-agent__templates" />
    </div>
  </PageFrame>
</template>

<style scoped>
.new-agent {
  max-width: 680px;
}
.new-agent__label {
  margin: 0 0 6px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.new-agent__error {
  margin: 12px 0 0;
  font-size: var(--fs-base);
  color: var(--err-ink);
}
.new-agent__templates {
  margin-top: 36px;
}
.new-agent__ways {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 12px;
}
</style>
