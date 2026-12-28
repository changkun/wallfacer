<script setup lang="ts">
// Joins an organization: the address of its server, then the code that somebody who is signed in
// there compares and confirms.
import { ref, watch } from 'vue';
import type { JoiningNow } from '../api/types.gen';
import { shortAddress, time } from '../lib/format';
import { useOrganizationsStore } from '../stores/organizations';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import CodeToEnter from '../ui/CodeToEnter.vue';
import SettingsCard from '../ui/SettingsCard.vue';

const props = defineProps<{ another: boolean; joining?: JoiningNow; /** What the server is told that this one is called. */ computer: string }>();

const organizations = useOrganizationsStore();
// What did not work is there to try once more.
const address = ref('');
watch(() => props.joining?.failure, (failure) => { if (failure) address.value ||= props.joining!.server; }, { immediate: true });
const asking = useAction(async () => {
  await organizations.join(address.value.trim());
  address.value = '';
}, { failed: 'This computer cannot join.', inline: true });
const stopping = useAction(async () => {
  address.value = props.joining?.server ?? '';
  await organizations.stopJoining();
}, { failed: 'The code is still waited for.' });
</script>

<template>
  <SettingsCard :title="another ? 'Join another organization' : 'Join an organization'">
    <div v-if="joining && !joining.failure" class="row row-stacks">
      <span class="row-main">
        <CodeToEnter :code="joining.code" />
        <span class="row-help" role="status">Sign in at {{ shortAddress(joining.server) }}, compare the code there and confirm it. It is valid until {{ time(joining.until) }}.</span>
        <span v-if="joining.exposed" class="row-help join__warning">Others on the network can read what goes to this server, because its address does not begin with https.</span>
      </span>
      <span class="row-end">
        <button type="button" class="btn quiet" :disabled="stopping.busy()" @click="stopping.run()">Cancel</button>
        <a class="btn sm" :href="joining.page" target="_blank" rel="noopener">Open the page <AppIcon name="external" /></a>
      </span>
    </div>
    <form v-else class="row row-stacks" aria-label="Join an organization" @submit.prevent="asking.run()">
      <span class="row-main">
        <span class="row-title">Address of its server</span>
        <span v-if="asking.error.value || joining?.failure" class="row-help join__problem" role="alert">{{ asking.error.value || joining?.failure }}</span>
        <span v-else class="row-help">A team shares boards, rules and comments there. It learns the name of this computer, {{ computer }}.</span>
      </span>
      <input v-model="address" class="row-end field" type="url" aria-label="Address of its server" placeholder="https://wallfacer.example.com" autocomplete="off" spellcheck="false">
      <button type="submit" class="btn sm" :disabled="asking.busy() || !address.trim()">{{ asking.busy() ? 'Asking…' : 'Join' }}</button>
    </form>
  </SettingsCard>
</template>

<style scoped>
.join__problem {
  color: var(--err-ink);
}
.join__warning {
  color: var(--warn-ink);
}
</style>
