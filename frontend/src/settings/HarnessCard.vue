<script setup lang="ts">
// One harness: whether it can be used, how it signs in, its models, and a test
// that asks its agent a short question.
import { computed, ref, useId } from 'vue';
import { api } from '../api/client';
import type { EnvConfig, EnvUpdatePayload, SandboxTestResponse } from '../api/types';
import HarnessLogo from '../harness/HarnessLogo.vue';
import { HARNESS } from '../lib/labels';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { changeOf, problemOf, type Drafts, type HarnessField, type HarnessSettings } from './harnessFields';
import { useHarnessSignIn } from './harnessSignIn';
import SettingsCard from '../ui/SettingsCard.vue';

const props = defineProps<{ of: HarnessSettings; env: EnvConfig; save: (patch: EnvUpdatePayload) => Promise<unknown>; reload: () => Promise<unknown> }>();
const drafts = defineModel<Drafts>({ required: true });

const config = useConfigStore();
const modelList = useId();
const name = HARNESS[props.of.id];

const usable = computed(() => config.server?.sandbox_usable?.[props.of.id] !== false);
const whyNot = computed(() => config.server?.sandbox_reasons?.[props.of.id] ?? 'It is not set up on this computer.');
const reads = computed(() => config.server?.toolless?.includes(props.of.id) === false);

const changes = computed(() => Object.fromEntries(props.of.fields.flatMap((f) => {
  const change = changeOf(f, props.env, drafts.value);
  return change === undefined ? [] : [[f.id, change]];
})) as Drafts);
const changed = computed(() => Object.keys(changes.value).length > 0);
const problem = (f: HarnessField) => problemOf(f, changes.value[f.id] ?? '');
const wrong = computed(() => props.of.fields.some(problem));

const valueOf = (f: HarnessField) => drafts.value[f.id] ?? (f.kind === 'secret' ? '' : props.env[f.id] ?? '');
const hintIn = (f: HarnessField) => (f.kind === 'secret' ? (props.env[f.id] ? `Saved: ${props.env[f.id]}` : 'Not set') : f.placeholder ?? '');
// The result of a test holds for what was in the fields when it ran.
function type(id: HarnessField['id'], text: string) {
  drafts.value = { ...drafts.value, [id]: text };
  result.value = null;
}
/** Empties the drafts of this card, but keeps what differs from those that are given. */
function forget(those = drafts.value) {
  const mine = new Set<string>(props.of.fields.map((f) => f.id));
  drafts.value = Object.fromEntries(Object.entries(drafts.value).filter(([id, text]) => !mine.has(id) || those[id as HarnessField['id']] !== text));
  result.value = null;
}

const saving = useAction(async () => {
  const sent = drafts.value;
  await props.save(changes.value);
  forget(sent);
}, { failed: 'The changes were not saved.', inline: true });
function discard() {
  forget();
  saving.clearError();
}

const result = ref<SandboxTestResponse | null>(null);
const passed = computed(() => result.value?.status === 'done');
const testing = useAction(async () => {
  result.value = null;
  const tested = JSON.stringify(changes.value);
  const answer = await api<SandboxTestResponse>('POST', '/api/env/test', { sandbox: props.of.id, ...changes.value });
  if (JSON.stringify(changes.value) === tested) result.value = answer;
  // A harness that had to be tested first can be used from now on.
  await config.load();
}, { failed: 'The test did not run.', inline: true });

const address = computed(() => (props.of.signIn ? changes.value[props.of.signIn.address] ?? props.env[props.of.signIn.address] : ''));
const models = computed(() => props.of.models?.(address.value ?? '') ?? []);
const signIn = useHarnessSignIn(props.of.signIn?.provider ?? '', async () => {
  result.value = null;
  await Promise.all([props.reload(), config.load()]);
});
</script>

<template>
  <SettingsCard :title="name">
    <template #icon><HarnessLogo :harness="of.id" :size="16" /></template>
    <template v-if="!usable" #state><span class="pill pill-warn">Not ready</span></template>

    <div class="row">
      <span class="row-main">
        <span v-if="!usable" class="harness-why">{{ whyNot }}</span>
        <span class="row-help">{{ of.about }}</span>
        <span v-if="reads" class="row-help">It has no way to work without tools: while it writes up a note, its agent can read files on this computer, but change none.</span>
        <span v-if="signIn.state.value === 'waiting'" class="row-help" role="status">
          Sign in on the page that was opened.
          <a class="link" :href="signIn.address.value" target="_blank" rel="noopener">Open it again</a>
        </span>
        <span v-if="signIn.error.value" class="row-help harness-wrong" role="alert">{{ signIn.error.value }}</span>
      </span>
      <span v-if="of.signIn && !address" class="row-end">
        <button v-if="signIn.state.value === 'waiting'" type="button" class="btn quiet" @click="signIn.cancel()">Cancel the sign-in</button>
        <button v-else type="button" class="btn quiet" :disabled="signIn.state.value === 'starting'" @click="signIn.start()">{{ of.signIn.label }}</button>
      </span>
    </div>

    <label v-for="f in of.fields" :key="f.id" class="row row-stacks harness-field">
      <span class="row-main">
        <span class="row-title">{{ f.label }}</span>
        <span v-if="problem(f)" class="row-help harness-wrong" role="alert">{{ problem(f) }}</span>
        <span v-else class="row-help">{{ f.help }}</span>
      </span>
      <input
        class="row-end field" :type="f.kind === 'secret' ? 'password' : 'text'" :value="valueOf(f)" :placeholder="hintIn(f)"
        :list="f.kind === 'model' && models.length ? modelList : undefined" :aria-invalid="!!problem(f)"
        autocomplete="off" spellcheck="false" @input="type(f.id, ($event.target as HTMLInputElement).value)"
      >
    </label>
    <datalist v-if="models.length" :id="modelList"><option v-for="m in models" :key="m" :value="m" /></datalist>

    <template #foot>
      <button type="button" class="btn quiet" :aria-label="`Test ${name}`" :disabled="testing.busy() || wrong" @click="testing.run()">Test</button>
      <div class="harness-result">
        <span v-if="testing.busy()" role="status"><AppIcon name="spinner" /> Asking the agent…</span>
        <span v-else-if="passed" role="status"><AppIcon name="check" class="harness-ok" /> It works.</span>
        <span v-else-if="result" class="harness-wrong" role="alert">The test failed. {{ result.result }}</span>
        <span v-if="testing.error.value" class="harness-wrong" role="alert">{{ testing.error.value }}</span>
        <span v-if="saving.error.value" class="harness-wrong" role="alert">{{ saving.error.value }}</span>
      </div>
      <button v-if="result?.reauth_available && of.signIn && signIn.state.value === 'none'" type="button" class="btn quiet" @click="signIn.start()">Sign in again</button>
      <template v-if="changed">
        <button type="button" class="btn quiet" :aria-label="`Discard the changes to ${name}`" :disabled="saving.busy()" @click="discard">Discard</button>
        <button type="button" class="btn sm" :aria-label="`Save ${name}`" :disabled="saving.busy() || wrong" @click="saving.run()">{{ saving.busy() ? 'Saving…' : 'Save' }}</button>
      </template>
    </template>
  </SettingsCard>
</template>

<style scoped>
.harness-field > .field[aria-invalid='true'] {
  border-color: var(--err);
}
.harness-why {
  font-size: var(--fs-base);
  line-height: 1.45;
}
.harness-result {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  font-size: var(--fs-sm);
  line-height: 1.45;
  overflow-wrap: anywhere;
}
.harness-result svg {
  vertical-align: -2px;
}
.harness-ok {
  color: var(--ok-ink);
}
.harness-wrong {
  color: var(--err-ink);
}
</style>
