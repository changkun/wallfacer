<script setup lang="ts">
// The connection to GitHub belongs to the person's latere.ai account and is
// made there; this tab shows it and leads there.
import { computed } from 'vue';
import { api } from '../api/client';
import DeviceSignInModal from '../shell/DeviceSignInModal.vue';
import { useSignIn } from '../shell/useSignIn';
import { useAuthStore } from '../stores/auth';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from './SettingsCard.vue';

interface Connection { connected: boolean; login?: string; can_connect: boolean; manage_url?: string }

const auth = useAuthStore();
const signIn = useSignIn();
const { modalOpen, modalProps } = signIn;

const signedIn = computed(() => !!auth.me);
const connection = useResource(
  async (signal) => (signedIn.value ? api<Connection>('GET', '/api/github/auth/status', undefined, signal) : undefined),
  { forgetOn: [signedIn] },
);
const now = computed(() => connection.data.value);
</script>

<template>
  <SettingsCard title="GitHub">
    <template v-if="now && signedIn" #state>
      <span class="pill" :class="now.connected ? 'pill-ok' : 'pill-neutral'">{{ now.connected ? 'Connected' : 'Not connected' }}</span>
    </template>
    <div v-if="!signedIn" class="row">
      <span class="row-main">
        <span class="row-title">Pull requests on GitHub</span>
        <span class="row-help">GitHub is connected once, in your latere.ai account. Sign in to use that connection here.</span>
      </span>
      <span class="row-end"><button type="button" class="btn sm" @click="signIn.start()">Sign in via latere.ai</button></span>
    </div>
    <div v-else-if="!now" class="card-pad"><LoadState :of="connection" failed="The connection to GitHub could not be read." /></div>
    <div v-else class="row">
      <span class="row-main">
        <span class="row-title">{{ now.connected ? `@${now.login}` : 'GitHub is not connected to your latere.ai account' }}</span>
        <span class="row-help">
          {{ now.connected || now.can_connect ? 'Tasks can open pull requests and comment on them once GitHub is connected.' : 'This installation of Wallfacer cannot use GitHub connections.' }}
        </span>
      </span>
      <span class="row-end">
        <button v-if="!now.connected" type="button" class="btn sm ghost" :disabled="connection.loading.value" @click="connection.reload()">Check again</button>
        <a
          v-if="now.connected || now.can_connect" class="btn sm" :class="{ ghost: now.connected }"
          :href="now.manage_url || 'https://auth.latere.ai/me'" target="_blank" rel="noopener"
        >{{ now.connected ? 'Manage' : 'Connect' }} at latere.ai <AppIcon name="external" /></a>
      </span>
    </div>
  </SettingsCard>
  <DeviceSignInModal v-if="modalOpen" v-bind="modalProps" @cancel="signIn.cancel()" @retry="signIn.start()" />
</template>
