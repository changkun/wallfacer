<script setup lang="ts">
// The organizations that this computer has joined, and how it joins one or leaves it.
import type { OrganizationHere, OrganizationsHere } from '../api/types';
import { t, tn } from '../i18n';
import { shortAddress } from '../lib/format';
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
const about = (o: OrganizationHere) => [shortAddress(o.server), o.person, tn(has(o), '{0} workspace', '{0} workspaces')].filter(Boolean).join(' · ');
const sync = (here: OrganizationsHere) => (here.organizations.length
  ? { word: t('Sync'), name: t('Sync boards, rules and comments') }
  : { word: t('Share comments'), name: t('Share comments on specs') });
const PROBLEM: Partial<Record<OrganizationHere['state'], string>> = {
  'signed-out': t('Disconnected. The sign-in is missing on this computer. Join again.'),
  refused: t('Disconnected. This computer was removed on the server. Join again.'),
};

const connecting = useAction((on: boolean) => organizations.connect(on), { failed: t('The setting was not saved.') });
const leaving = useAction((o: OrganizationHere) => organizations.leave(o.id), {
  failed: t('The organization was not left.'), key: (o) => o.id,
  done: (told, o) => (told ? '' : t('Left {0}, but the server could not be reached. Remove this computer there, under Account.', o.name)),
});
async function leave(o: OrganizationHere) {
  const sure = await dialog.confirm({
    title: t('Leave {0}?', o.name),
    message: has(o)
      ? t('This computer stops syncing boards, rules and comments. The workspaces stay here, without the team. You are still a member.')
      : t('This computer stops syncing boards, rules and comments. You are still a member.'),
    confirmLabel: t('Leave'),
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
          <button type="button" class="btn quiet" :aria-label="t('Leave {0}', o.name)" :disabled="leaving.busy(o.id)" @click="leave(o)">Leave</button>
        </span>
      </div>
      <div class="row">
        <span class="row-main">
          <span class="row-title" :title="sync(here).name">{{ sync(here).word }}</span>
          <span v-if="!here.organizations.length" class="row-help">Everyone who can read the repository can see them.</span>
        </span>
        <span class="row-end">
          <AppSwitch :on="here.on" :label="sync(here).name" hide-label :busy="connecting.busy()" @change="connecting.run($event)" />
        </span>
      </div>
    </SettingsCard>
    <JoinOrganization :joining="here.joining" :computer="here.computer" />
  </LoadState>
</template>

<style scoped>
.organizations__problem {
  color: var(--warn-ink);
}
</style>
