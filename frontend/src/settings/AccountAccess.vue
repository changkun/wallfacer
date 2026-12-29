<script setup lang="ts">
// The first line of an account: with what its agents get in, what the last test has found, and
// the buttons that test it and sign in to it.
import { computed } from 'vue';
import type { AccountTestResponse } from '../api/types';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import type { Action } from '../ui/action';
import CopyButton from '../ui/CopyButton.vue';
import type { AccountSettings } from './accountFields';
import type { SigningIn } from './accountSignIn';
import { usedBy, type Access } from './accountState';

const props = defineProps<{
  of: AccountSettings; name: string; access?: Access; elsewhere: boolean;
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
const uses = computed(() => usedBy({ of: props.of, access: props.access, elsewhere: props.elsewhere, is: is.value, works: !!checked.value?.works }));
const wrong = computed(() => {
  const signIn = props.signingIn;
  return signIn?.starting.error.value || signIn?.cancelling.error.value || signIn?.access.error.value
    || (is.value?.why ? `${is.value.why} Try again.` : '') || props.testing.error.value
    || (checked.value?.works === false ? checked.value.answer || 'The agent did not respond.' : '');
});
</script>

<template>
  <div class="row row-stacks access">
    <span class="row-main">
      <template v-if="waiting">
        <span class="row-title" role="status">Browser opened</span>
        <span class="row-help access__command">No page? Run <code>{{ is!.command }}</code> in a terminal.<CopyButton :text="is!.command" label="Copy command" /></span>
      </template>
      <template v-else>
        <span class="row-title access__uses">{{ uses.title }}</span>
        <!-- What was wrong stays until the test has ended, so that nothing moves meanwhile. -->
        <span v-if="wrong" class="row-help access__why" :class="{ wrong: !testing.busy() }" role="alert">{{ wrong }}</span>
        <span v-if="uses.help || checked" class="row-help">
          <span v-if="checked" :title="dateTime(checked.at, now)">Tested {{ ago(checked.at, now) }}</span><template v-if="uses.help && checked"> · </template>{{ uses.help }}
        </span>
      </template>
    </span>
    <span class="row-end">
      <button v-if="testable" type="button" class="btn quiet access__test" :class="{ 'at-end': !signingIn || !is || elsewhere }" :aria-label="`Test ${name}`" :disabled="testing.busy()" @click="testing.run()">Test</button>
      <template v-if="signingIn && is && !elsewhere">
        <button v-if="waiting" type="button" class="btn quiet at-end" :disabled="signingIn.cancelling.busy()" aria-label="Cancel sign-in" @click="signingIn.cancelling.run()">Cancel</button>
        <button
          v-else type="button" class="btn" :class="nobody ? 'sm' : 'quiet at-end'" :disabled="signingIn.starting.busy() || testing.busy()"
          :aria-label="is.signed_in ? `Reconnect ${name}` : `Sign in with ${name}`" @click="signingIn.starting.run()"
        >{{ is.signed_in ? 'Reconnect' : 'Sign in' }}</button>
      </template>
    </span>
  </div>
</template>

<style scoped>
.access {
  min-height: 67px; /* what it says has its room before it is there */
}
.access__uses,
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
@container (max-width: 560px) {
  .access {
    justify-content: center;
    min-height: calc(73px + var(--h-control-sm));
  }
  .access > .row-main {
    flex: none;
  }
  .access__test {
    margin-left: -8px; /* it begins the line there */
  }
}
</style>
