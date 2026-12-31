<script setup lang="ts">
// The agent at latere.ai, which works with the sign-in of this computer: how somebody signs in, what
// it still needs, and where goes what it reads.
import { computed } from 'vue';
import type { HostedAgent } from '../api/types.gen';
import { fromServer, t } from '../i18n';
import DeviceSignInModal from '../shell/DeviceSignInModal.vue';
import { useSignIn } from '../shell/useSignIn';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import CommandLine from '../ui/CommandLine.vue';

/** Without an agent nobody is signed in. */
defineProps<{ agent?: HostedAgent }>();

const config = useConfigStore();
const { modalOpen, modalProps, ...signIn } = useSignIn();
const offered = computed(() => config.server?.auth_enabled === true);
const looking = useAction(() => config.load(), { failed: t('The check did not run.'), inline: true });
</script>

<template>
  <div class="row" :class="{ 'row-stacks': agent?.missing }">
    <span class="row-main">
      <span class="row-title">Agent</span>
      <span v-if="agent?.missing" class="row-help latere-agent__missing">{{ fromServer(agent.missing) }}</span>
      <CommandLine v-if="agent?.command" :command="agent.command" />
      <span class="row-help">Works on tasks and in chats. What it reads is sent to latere.ai and saved there.</span>
      <span v-if="looking.error.value" class="row-help latere-agent__wrong" role="alert">{{ looking.error.value }}</span>
    </span>
    <span class="row-end">
      <button v-if="!agent && offered" type="button" class="btn quiet lead" :aria-label="t('Sign in with {0}', 'Latere')" @click="signIn.start()">Sign in</button>
      <button v-else-if="agent && !agent.ready" type="button" class="btn quiet" aria-label="Check the agent" :disabled="looking.busy()" @click="looking.run()">Check</button>
    </span>
  </div>
  <DeviceSignInModal v-if="modalOpen" v-bind="modalProps" @cancel="signIn.cancel()" @retry="signIn.start()" />
</template>

<style scoped>
.latere-agent__missing {
  color: var(--ink);
  overflow-wrap: anywhere;
}
.latere-agent__wrong {
  color: var(--err-ink);
}
</style>
