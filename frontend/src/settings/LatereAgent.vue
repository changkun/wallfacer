<script setup lang="ts">
// The agent at latere.ai, which works with the sign-in of this computer: how somebody signs in, the
// switch that connects the computer for it, what it still needs, and where goes what it reads.
import { computed, ref } from 'vue';
import type { HostedAgent, LatereTerms } from '../api/types.gen';
import { fromServer, t } from '../i18n';
import DeviceSignInModal from '../shell/DeviceSignInModal.vue';
import { useSignIn } from '../shell/useSignIn';
import { call } from '../stores/call';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import CommandLine from '../ui/CommandLine.vue';
import ConnectionTerms from './ConnectionTerms.vue';

/** Without an agent nobody is signed in. */
const props = defineProps<{ agent?: HostedAgent }>();

const config = useConfigStore();
const { modalOpen, modalProps, ...signIn } = useSignIn();
const offered = computed(() => config.server?.auth_enabled === true);
const looking = useAction(() => config.load(), { failed: t('The check did not run.'), inline: true });

/** What the switch says by being off is no sentence of its own. */
const missing = computed(() => (props.agent?.connection === 'off' ? '' : props.agent?.missing ?? ''));
/** What the person is asked before the computer is connected. */
const terms = ref<LatereTerms>();
const connecting = useAction(async (on: boolean, consent: string) => {
  const answer = await call('PUT /api/latere/connection', { body: { on, consent } });
  terms.value = answer.terms;
  if (!answer.terms) await config.load();
}, { failed: t('The connection was not changed.'), inline: true });
const wrong = computed(() => (terms.value ? '' : connecting.error.value) || looking.error.value);
function leave() {
  terms.value = undefined;
  connecting.clearError();
}
</script>

<template>
  <div class="row" :class="{ 'row-stacks': missing && !agent?.connection }">
    <span class="row-main">
      <span class="row-title">Agent</span>
      <span v-if="missing" class="row-help latere-agent__missing">{{ fromServer(missing) }}</span>
      <CommandLine v-if="agent?.command" :command="agent.command" />
      <a v-if="agent?.page" class="link latere-agent__page" :href="agent.page" target="_blank" rel="noopener">{{ t('Install {0}', 'latere') }} <AppIcon name="external" :size="12" /></a>
      <span class="row-help">Works on tasks and in chats. What it reads is sent to latere.ai and saved there.</span>
      <span v-if="agent?.ready && agent.connection === 'another'" class="row-help">Connected by another program.</span>
      <span v-if="wrong" class="row-help latere-agent__wrong" role="alert">{{ wrong }}</span>
    </span>
    <span class="row-end">
      <button v-if="!agent && offered" type="button" class="btn quiet lead" :aria-label="t('Sign in with {0}', 'Latere')" @click="signIn.start()">Sign in</button>
      <button v-if="missing" type="button" class="btn quiet" aria-label="Check the agent" :disabled="looking.busy()" @click="looking.run()">Check</button>
      <AppSwitch v-if="agent?.connection" :on="agent.connection === 'kept'" label="Agent" hide-label :busy="connecting.busy()" @change="connecting.run($event, '')" />
    </span>
  </div>
  <ConnectionTerms v-if="terms" :terms="terms" :busy="connecting.busy()" :wrong="connecting.error.value" @agree="connecting.run(true, terms.consent)" @close="leave" />
  <DeviceSignInModal v-if="modalOpen" v-bind="modalProps" @cancel="signIn.cancel()" @retry="signIn.start()" />
</template>

<style scoped>
.latere-agent__missing {
  color: var(--ink);
  overflow-wrap: anywhere;
}
.latere-agent__page {
  align-self: flex-start;
}
.latere-agent__wrong {
  color: var(--err-ink);
}
</style>
