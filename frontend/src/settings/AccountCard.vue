<script setup lang="ts">
// One account: whether agents can use its models, how to sign in to it, and a test that asks
// an agent a short question.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { EnvConfig, EnvUpdatePayload, AccountTestResponse } from '../api/types';
import AccountLogo from '../models/AccountLogo.vue';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import CopyButton from '../ui/CopyButton.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import { changeOf, problemOf, type AccountField, type AccountSettings, type Drafts } from './accountFields';
import { useAccountSignIn } from './accountSignIn';

const props = defineProps<{ of: AccountSettings; env: EnvConfig; save: (patch: EnvUpdatePayload) => Promise<unknown>; reload: () => Promise<unknown> }>();
const drafts = defineModel<Drafts>({ required: true });

const config = useConfigStore();
const account = computed(() => config.server?.models?.find((a) => a.account === props.of.id));
const name = computed(() => account.value?.label ?? '');
const install = computed(() => account.value?.install);

const changes = computed(() => Object.fromEntries(props.of.fields.flatMap((f) => {
  const change = changeOf(f, props.env, drafts.value);
  return change === undefined ? [] : [[f.id, change]];
})) as Drafts);
const changed = computed(() => Object.keys(changes.value).length > 0);
const problem = (f: AccountField) => problemOf(f, changes.value[f.id] ?? '');
const wrong = computed(() => props.of.fields.some(problem));

const valueOf = (f: AccountField) => drafts.value[f.id] ?? (f.kind === 'secret' ? '' : props.env[f.id] ?? '');
const hintIn = (f: AccountField) => (f.kind === 'secret' ? (props.env[f.id] ? `Saved: ${props.env[f.id]}` : 'Not set') : f.placeholder ?? '');
// The result of a test holds for what was in the fields when it ran.
function type(id: AccountField['id'], text: string) {
  drafts.value = { ...drafts.value, [id]: text };
  result.value = null;
}
/** Empties the drafts of this card, but keeps what differs from those that are given. */
function forget(those = drafts.value) {
  const mine = new Set<string>(props.of.fields.map((f) => f.id));
  drafts.value = Object.fromEntries(Object.entries(drafts.value).filter(([id, text]) => !mine.has(id) || those[id as AccountField['id']] !== text));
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

const result = ref<AccountTestResponse | null>(null);
const testing = useAction(async () => {
  result.value = null;
  const tested = JSON.stringify(changes.value);
  const answer = await api<AccountTestResponse>('POST', '/api/env/test', { account: props.of.id, ...changes.value });
  if (JSON.stringify(changes.value) === tested) result.value = answer;
  // The program that was missing may have been installed meanwhile.
  await config.load();
}, { failed: 'The test did not run.', inline: true });

const address = computed(() => (props.of.signIn ? changes.value[props.of.signIn.address] ?? props.env[props.of.signIn.address] : ''));
const signIn = useAccountSignIn(props.of.signIn?.provider ?? '', async () => {
  result.value = null;
  await Promise.all([props.reload(), config.load()]);
});
</script>

<template>
  <SettingsCard :title="name">
    <template #icon><AccountLogo :account="of.id" /></template>
    <template v-if="account?.ready === false" #state><span class="pill pill-warn">Not ready</span></template>

    <div class="row">
      <span class="row-main">
        <span v-if="account?.missing" class="account-why">{{ account.missing }}</span>
        <span v-if="install?.command" class="account-install"><code>{{ install.command }}</code><CopyButton :text="install.command" label="Copy the command" /></span>
        <a v-if="install?.page" class="link account-page" :href="install.page" target="_blank" rel="noopener">How {{ install.name }} is installed</a>
        <span class="row-help">{{ of.about }}</span>
        <span v-if="account?.reads" class="row-help">Its agents always have the tools that read: while one writes up a note or reads a pull request, it can read files on this computer, but change none.</span>
        <span v-if="signIn.state.value === 'waiting'" class="row-help" role="status">
          Sign in on the page that was opened.
          <a class="link" :href="signIn.address.value" target="_blank" rel="noopener">Open it again</a>
        </span>
        <span v-if="signIn.error.value" class="row-help account-wrong" role="alert">{{ signIn.error.value }}</span>
      </span>
      <span v-if="of.signIn && !address" class="row-end">
        <button v-if="signIn.state.value === 'waiting'" type="button" class="btn quiet" @click="signIn.cancel()">Cancel the sign-in</button>
        <button v-else type="button" class="btn quiet" :disabled="signIn.state.value === 'starting'" @click="signIn.start()">{{ of.signIn.label }}</button>
      </span>
    </div>

    <label v-for="f in of.fields" :key="f.id" class="row row-stacks account-field">
      <span class="row-main">
        <span class="row-title">{{ f.label }}</span>
        <span v-if="problem(f)" class="row-help account-wrong" role="alert">{{ problem(f) }}</span>
        <span v-else class="row-help">{{ f.help }}</span>
      </span>
      <input
        class="row-end field" :type="f.kind === 'secret' ? 'password' : 'text'" :value="valueOf(f)" :placeholder="hintIn(f)"
        :aria-invalid="!!problem(f)"
        autocomplete="off" spellcheck="false" @input="type(f.id, ($event.target as HTMLInputElement).value)"
      >
    </label>

    <template #foot>
      <button type="button" class="btn quiet" :aria-label="`Test ${name}`" :disabled="testing.busy() || wrong" @click="testing.run()">Test</button>
      <div class="account-result">
        <span v-if="testing.busy()" role="status"><AppIcon name="spinner" /> Asking the agent…</span>
        <span v-else-if="result?.works" role="status"><AppIcon name="check" class="account-ok" /> It works.</span>
        <span v-else-if="result" class="account-wrong" role="alert">The test failed. {{ result.answer }}</span>
        <span v-if="testing.error.value" class="account-wrong" role="alert">{{ testing.error.value }}</span>
        <span v-if="saving.error.value" class="account-wrong" role="alert">{{ saving.error.value }}</span>
      </div>
      <button v-if="result?.sign_in_again && of.signIn && signIn.state.value === 'none'" type="button" class="btn quiet" @click="signIn.start()">Sign in again</button>
      <template v-if="changed">
        <button type="button" class="btn quiet" :aria-label="`Discard the changes to ${name}`" :disabled="saving.busy()" @click="discard">Discard</button>
        <button type="button" class="btn sm" :aria-label="`Save ${name}`" :disabled="saving.busy() || wrong" @click="saving.run()">{{ saving.busy() ? 'Saving…' : 'Save' }}</button>
      </template>
    </template>
  </SettingsCard>
</template>

<style scoped>
.account-field > .field[aria-invalid='true'] {
  border-color: var(--err);
}
.account-why {
  font-size: var(--fs-base);
  line-height: 1.45;
}
.account-install {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 3px 0;
}
.account-install code {
  min-width: 0;
  padding: 3px 7px;
  border-radius: var(--r-sm);
  background: var(--bg-sunk);
  font-size: var(--fs-sm);
  overflow-wrap: anywhere;
}
.account-page {
  align-self: flex-start;
  font-size: var(--fs-sm);
}
.account-result {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  font-size: var(--fs-sm);
  line-height: 1.45;
  overflow-wrap: anywhere;
}
.account-result svg {
  vertical-align: -2px;
}
.account-ok {
  color: var(--ok-ink);
}
.account-wrong {
  color: var(--err-ink);
}
</style>
