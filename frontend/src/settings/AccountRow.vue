<script setup lang="ts">
// One account: with what its agents get in and whether they can use its models. Behind it are
// signing in, a test that asks an agent a short question, and the keys that can be used in the
// place of a sign-in.
import { computed, ref } from 'vue';
import type { AccountTestResponse, EnvConfig } from '../api/types';
import { fromServer, t } from '../i18n';
import AccountLogo from '../models/AccountLogo.vue';
import { call } from '../stores/call';
import { useConfigStore } from '../stores/config';
import { Dropped, useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import CommandLine from '../ui/CommandLine.vue';
import { useDialogStore } from '../ui/dialog';
import OpenRow from '../ui/OpenRow.vue';
import AccountAccess from './AccountAccess.vue';
import AccountFields from './AccountFields.vue';
import { changeOf, problemOf, type AccountField, type AccountSettings, type Drafts } from './accountFields';
import { useAccountSignIn } from './accountSignIn';
import { ACCOUNT_STATE, stateOf, usedBy, type Access } from './accountState';
import type { EnvChange } from './env';
import LatereAgent from './LatereAgent.vue';

const props = defineProps<{ of: AccountSettings; env: EnvConfig; save: (change: EnvChange) => Promise<unknown>; reload: () => Promise<unknown> }>();
const drafts = defineModel<Drafts>({ required: true });

const open = ref(false);
const config = useConfigStore();
const dialog = useDialogStore();
const account = computed(() => config.server?.models?.find((a) => a.account === props.of.id));
const name = computed(() => fromServer(account.value?.label ?? ''));
const install = computed(() => account.value?.install);

const changes = computed(() => Object.fromEntries(props.of.fields.flatMap((f) => {
  const change = changeOf(f, props.env, drafts.value);
  return change === undefined ? [] : [[f.id, change]];
})) as Drafts);
const changed = computed(() => Object.keys(changes.value).length > 0);
const problem = (f: AccountField) => problemOf(f, changes.value[f.id] ?? '');
const wrong = computed(() => props.of.fields.some(problem));

const ask = (typed: Drafts) => call('POST /api/env/test', { body: { account: props.of.id, ...typed } });
/** Tests what is saved. The server remembers what came of it. */
const testing = useAction(async () => {
  await ask({});
  await config.load();
}, { failed: t('The test did not run.'), inline: true });

const signingIn = props.of.signIn && useAccountSignIn(props.of.id, (signedIn) => Promise.all([props.reload(), config.load(), signedIn && testing.run()]));
const is = computed(() => signingIn?.access.data.value);
const elsewhere = computed(() => !!props.of.signIn && !!props.env[props.of.signIn.address]);
const access = computed<Access | undefined>(() => {
  if (!signingIn) {
    if (props.of.fields.some((f) => f.kind === 'secret' && props.env[f.id])) return 'key';
    return props.of.program ? 'program' : account.value?.agent?.ready ? 'sign_in' : 'none';
  }
  // Not every program takes the key of a terminal, and the server knows which do.
  return is.value?.by === 'shell' && !account.value?.ready ? 'none' : is.value?.by;
});
const looking = useAction(async () => { await Promise.all([config.load(), signingIn?.access.reload()]); }, { failed: t('The check did not run.'), inline: true });
const now = computed(() => (looking.busy() ? 'checking' : changed.value && !open.value ? 'not_saved' : stateOf({
  account: account.value, access: access.value, elsewhere: elsewhere.value,
  signingIn: is.value?.state === 'waiting', testing: testing.busy() || saving.busy(), asking: !!signingIn && !is.value && !signingIn.access.error.value,
})));
const state = computed(() => now.value && ACCOUNT_STATE[now.value]);
const uses = computed(() => usedBy({ of: props.of, access: access.value, elsewhere: elsewhere.value, is: is.value, works: !!account.value?.checked?.works }));

/** What a test found of something that is typed and not saved. It holds for what was in the fields when it ran. */
const tried = ref<{ typed: string; result: AccountTestResponse } | null>(null);
const typed = computed(() => JSON.stringify(changes.value));
const found = computed(() => (tried.value?.typed === typed.value ? tried.value.result : null));
const trying = useAction(async () => {
  const sent = typed.value;
  tried.value = null;
  tried.value = { typed: sent, result: await ask(changes.value) };
}, { failed: t('The test did not run.'), inline: true });

/** Empties the drafts of this card, but keeps what differs from those that are given. */
function forget(those = drafts.value) {
  const mine = new Set<string>(props.of.fields.map((f) => f.id));
  drafts.value = Object.fromEntries(Object.entries(drafts.value).filter(([id, text]) => !mine.has(id) || those[id as AccountField['id']] !== text));
  tried.value = null;
}
const saving = useAction(async () => {
  const sent = drafts.value;
  await props.save(changes.value);
  forget(sent);
  await signingIn?.access.reload();
  if (!install.value && access.value !== 'none') void testing.run();
}, { failed: t('The changes were not saved.'), inline: true });
function discard() {
  forget();
  saving.clearError();
  trying.clearError();
}
const removing = useAction(async (f: AccountField) => {
  const sure = await dialog.confirm({
    title: t('Remove {0}?', f.name), message: t('It is deleted from this computer. Agents then use your other credentials, if there are any.'), confirmLabel: t('Remove'), danger: true,
  });
  if (!sure) throw new Dropped();
  await props.save({ remove: [f.id] });
  await signingIn?.access.reload();
}, { failed: t('It was not removed.'), inline: true });
</script>

<template>
  <OpenRow v-model:open="open" :name="name" :note="install ? '' : uses.title">
    <template #icon><AccountLogo :account="of.id" :size="18" /></template>
    <template #state><span class="account-status" role="status"><span v-if="state" class="state account-state" :class="state.look">{{ state.label }}</span></span></template>

    <div v-if="install" class="row">
      <span class="row-main">
        <span v-if="install.command || !install.page" class="row-title">{{ install.command ? t('Install {0}', install.name) : account!.missing }}</span>
        <CommandLine v-if="install.command" :command="install.command" />
        <a v-if="install.page" class="row-title link account-page" :href="install.page" target="_blank" rel="noopener">Install {{ install.name }} <AppIcon name="external" :size="12" /></a>
        <span v-if="looking.error.value" class="row-help account-wrong" role="alert">{{ looking.error.value }}</span>
      </span>
      <span class="row-end"><button type="button" class="btn quiet" :aria-label="t('Check for {0}', install.name)" :disabled="looking.busy()" @click="looking.run()">Check</button></span>
    </div>
    <AccountAccess
      v-else-if="access !== 'none' || of.signIn" :name="name" :help="uses.help" :access="access" :elsewhere="elsewhere" :signing-in="signingIn" :checked="account?.checked" :testing="testing" :changed="changed"
    />
    <LatereAgent v-if="of.id === 'latere'" :agent="account?.agent" />
    <AccountFields v-if="of.fields.length" v-model="drafts" :of="of" :env="env" :problem="problem" :removing="removing" />

    <footer v-if="changed" class="card-foot">
      <button type="button" class="btn quiet at-edge" :aria-label="t('Test {0}', name)" :disabled="trying.busy() || saving.busy() || wrong" @click="trying.run()">Test</button>
      <div class="account-result">
        <span v-if="trying.busy()" class="state state-run pulse" role="status">Testing…</span>
        <span v-else-if="found?.works" class="state state-ok" role="status">Test passed</span>
        <span v-else-if="found" class="account-wrong" role="alert">The test failed. {{ fromServer(found.answer ?? '') }}</span>
        <span v-if="trying.error.value" class="account-wrong" role="alert">{{ trying.error.value }}</span>
        <span v-if="saving.error.value" class="account-wrong" role="alert">{{ saving.error.value }}</span>
      </div>
      <button type="button" class="btn quiet" :aria-label="t('Discard the changes to {0}', name)" :disabled="saving.busy()" @click="discard">Discard</button>
      <button type="button" class="btn sm" :aria-label="t('Save {0}', name)" :disabled="saving.busy() || wrong" @click="saving.run()">{{ saving.busy() ? t('Saving…') : t('Save') }}</button>
    </footer>
  </OpenRow>
</template>

<style scoped>
.account-status {
  display: flex;
}
.account-state.is-soon {
  animation: fade 200ms 250ms backwards; /* most answers are here before */
}
.account-page {
  align-self: flex-start;
}
.account-result {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  min-width: 0;
  font-size: var(--fs-sm);
  line-height: 1.45;
  overflow-wrap: anywhere;
}
.account-wrong {
  color: var(--err-ink);
}
</style>
