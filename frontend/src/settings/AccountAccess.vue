<script setup lang="ts">
// With what the agents of an account get in to it, and signing in to it.
import { computed } from 'vue';
import CopyButton from '../ui/CopyButton.vue';
import type { AccountSettings } from './accountFields';
import type { SigningIn } from './accountSignIn';

const props = defineProps<{ of: Required<AccountSettings>['signIn']; signingIn: SigningIn; /** Another address than that of the provider is used, which knows no sign-in. */ elsewhere: boolean }>();

const is = computed(() => props.signingIn.access.data.value);
const waiting = computed(() => is.value?.state === 'waiting');
const uses = computed(() => {
  switch (is.value?.by) {
    case 'sign_in': return { title: 'Signed in' };
    case 'token': return { title: 'The token below is used', help: 'Signing in takes its place.' };
    case 'key': return { title: 'The API key below is used', help: is.value.signed_in ? 'Remove it to use your sign-in.' : '' };
    case 'shell': return { title: 'A key of your terminal is used', help: 'It was set there when Wallfacer started. Sign in to use your account in its place.' };
    case 'command': return { title: `The key from the settings of ${props.of.program} is used`, help: 'A command there (apiKeyHelper) prints it. It counts before a sign-in.' };
    case 'none': return props.elsewhere ? { title: 'No key for this address yet' } : { title: 'Not signed in' };
    default: return { title: '' };
  }
});
const wrong = computed(() => props.signingIn.starting.error.value || props.signingIn.cancelling.error.value || props.signingIn.access.error.value
  || (is.value?.why ? `${is.value.why} Try again.` : ''));
</script>

<template>
  <div class="row access">
    <span class="row-main">
      <template v-if="waiting">
        <span class="row-title" role="status">Sign in on the page that opened in your browser</span>
        <span class="row-help access__command">No page? Run <code>{{ is!.command }}</code> in a terminal.<CopyButton :text="is!.command" label="Copy the command" /></span>
      </template>
      <template v-else>
        <span class="row-title">{{ uses.title }}</span>
        <span v-if="uses.help" class="row-help">{{ uses.help }}</span>
        <span v-if="wrong" class="row-help access__wrong" role="alert">{{ wrong }}</span>
      </template>
    </span>
    <span v-if="is && !elsewhere" class="row-end">
      <button v-if="waiting" type="button" class="btn quiet" :disabled="signingIn.cancelling.busy()" @click="signingIn.cancelling.run()">Cancel the sign-in</button>
      <button
        v-else type="button" class="btn" :class="is.by === 'none' || is.by === 'shell' ? 'sm' : 'quiet'" :disabled="signingIn.starting.busy()"
        @click="signingIn.starting.run()"
      >{{ is.signed_in ? 'Sign in again' : of.label }}</button>
    </span>
  </div>
</template>

<style scoped>
.access {
  min-height: 52px; /* what it says has its room before it is there */
}
.access__command {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
}
.access__wrong {
  color: var(--err-ink);
}
</style>
