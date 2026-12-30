<script setup lang="ts">
// What the last test of an account has found, and the buttons that test it and sign in to it.
import { computed } from 'vue';
import type { AccountTestResponse } from '../api/types';
import { fromServer, t } from '../i18n';
import { ago, dateTime, sentences } from '../lib/format';
import { useNow } from '../lib/useNow';
import type { Action } from '../ui/action';
import CopyButton from '../ui/CopyButton.vue';
import type { SigningIn } from './accountSignIn';
import type { Access } from './accountState';

const props = defineProps<{
  name: string; access?: Access; elsewhere: boolean;
  /** What to do about the credentials that are used. */
  help?: string;
  /** For an account that can be signed in to from here. */
  signingIn?: SigningIn;
  checked?: AccountTestResponse;
  testing: Action<[]>;
  /** Something is typed and not saved, which has a test of its own. */
  changed: boolean;
}>();

const now = useNow();
const is = computed(() => props.signingIn?.access.data.value);
const waiting = computed(() => is.value?.state === 'waiting');
const nobody = computed(() => props.access === 'none');
const testable = computed(() => !waiting.value && !props.changed && (nobody.value ? props.elsewhere : !!props.access || !!props.signingIn?.access.error.value));
const checked = computed(() => (nobody.value && !props.elsewhere ? undefined : props.checked));
const wrong = computed(() => {
  const signIn = props.signingIn;
  return signIn?.starting.error.value || signIn?.cancelling.error.value || signIn?.access.error.value
    || (is.value?.why ? sentences(fromServer(is.value.why), t('Try again.')) : '') || props.testing.error.value
    || (checked.value?.works === false ? fromServer(checked.value.answer ?? '') || t('The agent did not respond.') : '');
});
</script>

<template>
  <div class="row" :class="{ 'row-stacks': wrong || waiting }">
    <span class="row-main">
      <template v-if="waiting">
        <span class="row-title" role="status">Browser opened</span>
        <span class="row-help access__command">No page? Run <code>{{ is!.command }}</code> in a terminal.<CopyButton :text="is!.command" label="Copy command" /></span>
      </template>
      <template v-else>
        <span class="row-title" :title="checked && dateTime(checked.at, now)">{{ checked ? t('Tested {0}', ago(checked.at, now)) : t('Connection') }}</span>
        <!-- What was wrong stays until the test has ended, so that nothing moves meanwhile. -->
        <span v-if="wrong" class="row-help access__why" :class="{ wrong: !testing.busy() }" role="alert">{{ wrong }}</span>
        <span v-if="help" class="row-help">{{ help }}</span>
      </template>
    </span>
    <span class="row-end">
      <button v-if="testable" type="button" class="btn quiet" :aria-label="t('Test {0}', name)" :disabled="testing.busy()" @click="testing.run()">Test</button>
      <template v-if="signingIn && is && !elsewhere">
        <button v-if="waiting" type="button" class="btn quiet" :disabled="signingIn.cancelling.busy()" aria-label="Cancel sign-in" @click="signingIn.cancelling.run()">Cancel</button>
        <button
          v-else type="button" class="btn quiet" :class="{ lead: nobody }" :disabled="signingIn.starting.busy() || testing.busy()"
          :aria-label="is.signed_in ? t('Reconnect {0}', name) : t('Sign in with {0}', name)" @click="signingIn.starting.run()"
        >{{ is.signed_in ? t('Reconnect') : t('Sign in') }}</button>
      </template>
    </span>
  </div>
</template>

<style scoped>
.access__why {
  overflow-wrap: anywhere;
}
.access__why.wrong {
  color: var(--err-ink);
}
.access__command {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 4px;
}
.access__command > :last-child {
  margin-block: -4px; /* the line is as high as one without it */
}
</style>
