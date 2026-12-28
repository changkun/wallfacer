<script setup lang="ts">
// One account: whether agents can use its models, how to sign in to it, and a test that asks
// an agent a short question.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { EnvConfig, EnvUpdatePayload, AccountTestResponse } from '../api/types';
import AccountAccess from './AccountAccess.vue';
import AccountLogo from '../models/AccountLogo.vue';
import { useConfigStore } from '../stores/config';
import { Dropped, useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import CopyButton from '../ui/CopyButton.vue';
import { useDialogStore } from '../ui/dialog';
import SettingsCard from '../ui/SettingsCard.vue';
import { changeOf, problemOf, type AccountField, type AccountSettings, type Drafts } from './accountFields';
import { useAccountSignIn } from './accountSignIn';

const props = defineProps<{ of: AccountSettings; env: EnvConfig; save: (patch: EnvUpdatePayload) => Promise<unknown>; reload: () => Promise<unknown> }>();
const drafts = defineModel<Drafts>({ required: true });

const config = useConfigStore();
const dialog = useDialogStore();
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
  await signingIn?.access.reload();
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

const signingIn = props.of.signIn && useAccountSignIn(props.of.id, async () => {
  result.value = null;
  await Promise.all([props.reload(), config.load()]);
});
const by = computed(() => signingIn?.access.data.value?.by);
const elsewhere = computed(() => !!props.of.signIn && !!props.env[props.of.signIn.address]);
// Whether anybody is signed in to an account is known to its program alone, which was asked.
const ready = computed(() => account.value?.ready !== false && by.value !== 'none');
/** What is missing, unless the line about the sign-in says it. */
const missing = computed(() => (install.value || !signingIn ? account.value?.missing : ''));

type Secret = NonNullable<EnvUpdatePayload['remove']>[number];
const removing = useAction(async (f: AccountField) => {
  const sure = await dialog.confirm({
    title: `Remove the ${f.label}?`, message: 'It is deleted from this computer. Agents then use what is left to get in.', confirmLabel: 'Remove', danger: true,
  });
  if (!sure) throw new Dropped();
  await props.save({ remove: [f.id as Secret] });
  result.value = null;
  await signingIn?.access.reload();
}, { failed: 'It was not removed.', inline: true });
</script>

<template>
  <SettingsCard :title="name">
    <template #icon><AccountLogo :account="of.id" /></template>
    <template v-if="!ready" #state><span class="state state-warn">Not ready</span></template>

    <AccountAccess v-if="signingIn && !install" :of="of.signIn!" :signing-in="signingIn" :elsewhere="elsewhere" />
    <div v-if="missing || install || of.about || account?.reads" class="row">
      <span class="row-main">
        <span v-if="missing" class="account-why">{{ missing }}</span>
        <span v-if="install?.command" class="account-install"><code>{{ install.command }}</code><CopyButton :text="install.command" label="Copy the command" /></span>
        <a v-if="install?.page" class="link account-page" :href="install.page" target="_blank" rel="noopener">How {{ install.name }} is installed</a>
        <span v-if="of.about" class="row-help">{{ of.about }}</span>
        <span v-if="account?.reads" class="row-help">Its agents can read files on this computer even while they only write up a note. They change none.</span>
      </span>
    </div>

    <div v-for="f in of.fields" :key="f.id" class="row row-stacks">
      <label class="row-main" :for="`account-${f.id}`">
        <span class="row-title">{{ f.label }}</span>
        <span v-if="problem(f)" class="row-help account-wrong" role="alert">{{ problem(f) }}</span>
        <span v-else class="row-help">{{ f.help }}</span>
      </label>
      <span class="row-end account-value">
        <input
          :id="`account-${f.id}`" class="field" :type="f.kind === 'secret' ? 'password' : 'text'" :value="valueOf(f)" :placeholder="hintIn(f)"
          :aria-invalid="!!problem(f)"
          autocomplete="off" spellcheck="false" @input="type(f.id, ($event.target as HTMLInputElement).value)"
        >
        <button
          v-if="f.kind === 'secret' && env[f.id]" type="button" class="btn quiet danger" :aria-label="`Remove the ${f.label}`" :disabled="removing.busy()"
          @click="removing.run(f)"
        >Remove</button>
      </span>
    </div>

    <template #foot>
      <button type="button" class="btn quiet" :aria-label="`Test ${name}`" :disabled="testing.busy() || wrong" @click="testing.run()">Test</button>
      <div class="account-result">
        <span v-if="testing.busy()" role="status"><AppIcon name="spinner" /> Asking the agent…</span>
        <span v-else-if="result?.works" role="status"><AppIcon name="check" class="account-ok" /> It works.</span>
        <span v-else-if="result" class="account-wrong" role="alert">The test failed. {{ result.answer }}</span>
        <span v-if="testing.error.value" class="account-wrong" role="alert">{{ testing.error.value }}</span>
        <span v-if="saving.error.value" class="account-wrong" role="alert">{{ saving.error.value }}</span>
        <span v-if="removing.error.value" class="account-wrong" role="alert">{{ removing.error.value }}</span>
      </div>
      <template v-if="changed">
        <button type="button" class="btn quiet" :aria-label="`Discard the changes to ${name}`" :disabled="saving.busy()" @click="discard">Discard</button>
        <button type="button" class="btn sm" :aria-label="`Save ${name}`" :disabled="saving.busy() || wrong" @click="saving.run()">{{ saving.busy() ? 'Saving…' : 'Save' }}</button>
      </template>
    </template>
  </SettingsCard>
</template>

<style scoped>
.account-value {
  width: 340px;
}
.account-value > .field {
  flex: 1;
  min-width: 0;
}
.account-value > .field[aria-invalid='true'] {
  border-color: var(--err);
}
@media (max-width: 720px) {
  .account-value {
    width: 100%;
  }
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
