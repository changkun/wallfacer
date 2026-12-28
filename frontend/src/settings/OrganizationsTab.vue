<script setup lang="ts">
// The organizations that this computer has joined, and how it joins one or leaves it.
import type { OrganizationHere } from '../api/types';
import { plural, shortAddress } from '../lib/format';
import { useOrganizationsNow, useOrganizationsStore } from '../stores/organizations';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import AppSwitch from '../ui/AppSwitch.vue';
import { useDialogStore } from '../ui/dialog';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import JoinOrganization from './JoinOrganization.vue';

const organizations = useOrganizationsStore();
const workspaces = useWorkspacesStore();
const dialog = useDialogStore();
useOrganizationsNow();

const has = (o: OrganizationHere) => workspaces.workspaces.filter((w) => w.organization === o.id).length;
const about = (o: OrganizationHere) => [shortAddress(o.server), o.person, plural(has(o), 'workspace')].filter(Boolean).join(' · ');
const PROBLEM: Partial<Record<OrganizationHere['state'], string>> = {
  'signed-out': 'Not connected: this computer cannot read what it needs to sign in. Join it again.',
  refused: 'Not connected: the server no longer knows this computer. Join it again.',
};

const connecting = useAction((on: boolean) => organizations.connect(on), { failed: 'Nothing has changed.' });
const leaving = useAction((o: OrganizationHere) => organizations.leave(o.id), {
  failed: 'This computer has not left.', key: (o) => o.id,
  done: (told, o) => (told ? '' : `This computer has left ${o.name}, but the server could not be told. Disconnect it there too, under Account.`),
});
async function leave(o: OrganizationHere) {
  const sure = await dialog.confirm({
    title: `Leave ${o.name} with this computer?`,
    message: `Its boards, rules and comments no longer come here, and nothing goes there. ${has(o) ? 'Its workspaces stay here and are only yours, until this computer joins it again. ' : ''}You are still a member.`,
    confirmLabel: 'Leave',
    danger: true,
  });
  if (sure) await leaving.run(o);
}
</script>

<template>
  <LoadState v-slot="{ value: here }" :of="organizations.here" failed="The organizations could not be loaded.">
    <SettingsCard v-if="here.organizations.length || here.comments" title="Organizations" bare>
      <div v-for="o in here.organizations" :key="o.id" class="row">
        <span class="row-main">
          <span class="row-title">{{ o.name }}</span>
          <span class="row-help">{{ about(o) }}</span>
          <span v-if="PROBLEM[o.state]" class="row-help organizations__problem">{{ PROBLEM[o.state] }}</span>
        </span>
        <span class="row-end">
          <span v-if="o.state === 'connecting'" class="row-meta" role="status">Connecting…</span>
          <button type="button" class="btn quiet" :aria-label="`Leave ${o.name}`" :disabled="leaving.busy(o.id)" @click="leave(o)">Leave</button>
        </span>
      </div>
      <div class="row">
        <span class="row-main">
          <span class="row-title">{{ here.organizations.length ? 'Connect to them' : 'Share comments on specs' }}</span>
          <span class="row-help">{{ here.organizations.length ? 'Off, nothing goes there and nothing comes from there.' : 'With everybody who can read the repository, over the server that this Wallfacer was started with.' }}</span>
        </span>
        <span class="row-end">
          <AppSwitch :on="here.on" :label="here.organizations.length ? 'Connect to them' : 'Share comments on specs'" hide-label :busy="connecting.busy()" @change="connecting.run($event)" />
        </span>
      </div>
    </SettingsCard>
    <JoinOrganization :another="here.organizations.length > 0" :joining="here.joining" :computer="here.computer" />
  </LoadState>
</template>

<style scoped>
.organizations__problem {
  color: var(--warn-ink);
}
</style>
