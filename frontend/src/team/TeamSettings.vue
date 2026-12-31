<script setup lang="ts">
// To whom a workspace belongs, and what others have of it: its board is shared, or can be. Only
// with an organization that this computer has joined is there anybody to share it with.
import { computed } from 'vue';
import type { Workspace } from '../api/types';
import { t } from '../i18n';
import { sentences } from '../lib/format';
import { call } from '../stores/call';
import { ONLY_YOU, useOrganizationsStore } from '../stores/organizations';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import { useDialogStore } from '../ui/dialog';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import BoardRows from './BoardRows.vue';
import { useLeavingBoard } from './leave';
import { useTeamStore } from './team';

const props = defineProps<{ workspace: Workspace; /** It is the one that this tab shows. */ open: boolean; busy: (change: string) => boolean }>();
const emit = defineEmits<{ save: [change: { organization: string } | { shown: false }] }>();

const team = useTeamStore();
const organizations = useOrganizationsStore();
const workspaces = useWorkspacesStore();
const dialog = useDialogStore();
const { leave, busy: leaving } = useLeavingBoard();

const organization = computed(() => organizations.of(props.workspace.organization));
const owners = computed(() => [
  ...organizations.owners.filter((o) => o.open || o.id === props.workspace.organization).map((o) => ({
    value: o.id, label: o.name, hint: o.joined ? t('Its rules apply, and its members see comments on specs') : t('Organization at latere.ai'),
  })),
  { value: ONLY_YOU.id, label: ONLY_YOU.name },
]);
const board = computed(() => (props.open && props.workspace.team_board ? team.board : null));

const sharing = useAction(async () => { await workspaces.put(await call('POST /team', { body: {} })); }, { failed: t('The board is not shared.'), inline: true });
async function share({ name, server }: { name: string; server: string }) {
  const sure = await dialog.confirm({
    title: t('Share this board with {0}?', name),
    message: sentences(
      t('Members who can read all of its repositories can see open tasks, add tasks and take unassigned ones. Task texts, attached files and messages are stored on {0}.', server),
      t('Code, notes, agent conversations and finished tasks stay on this computer.'),
    ),
    confirmLabel: t('Share'),
  });
  if (sure) await sharing.run();
}
const down = (now: Workspace | null) => now && workspaces.put(now);
</script>

<template>
  <SettingsCard v-if="organizations.owners.length || !workspace.team_board" title="Team" bare>
    <div v-if="organizations.owners.length" class="row">
      <span class="row-main"><span class="row-title">Owner</span></span>
      <span class="row-end" :title="workspace.team_board ? t('Leave the team board first') : undefined">
        <AppSelect
          small :model-value="workspace.organization" :options="owners" aria-label="Owner" :disabled="!!workspace.team_board || busy('organization')"
          @update:model-value="emit('save', { organization: $event })"
        />
      </span>
    </div>
    <LoadState v-if="!workspace.team_board" :of="organizations.here" :lines="1" failed="The team settings could not be loaded.">
      <div v-if="organization" class="row">
        <span class="row-main">
          <span class="row-title">Board</span>
          <span v-if="sharing.error.value" class="row-help team-settings__problem" role="alert">{{ sharing.error.value }}</span>
        </span>
        <span class="row-end"><button type="button" class="btn quiet" :disabled="!open || sharing.busy()" :title="open ? undefined : t('Open the workspace first')" @click="share(organization)">{{ sharing.busy() ? t('Sharing…') : t('Share…') }}</button></span>
      </div>
      <div v-if="organization && workspace.shown" class="row">
        <span class="row-main"><span class="row-title">Task titles</span></span>
        <span class="row-end"><span class="team-settings__state">Visible to {{ organization.name }}</span><button type="button" class="btn quiet" :disabled="busy('shown')" @click="emit('save', { shown: false })">Hide</button></span>
      </div>
    </LoadState>
  </SettingsCard>
  <SettingsCard v-if="workspace.team_board" title="Board">
    <BoardRows v-if="board" :board="board" @down="down">
      <button type="button" class="btn quiet" :disabled="leaving()" @click="leave(true)">Leave…</button>
    </BoardRows>
    <div v-else class="row">
      <span class="row-main team-settings__state">{{ open ? t('Not available') : t('Not open') }}</span>
      <span class="row-end"><button type="button" class="btn quiet" :disabled="!open || leaving()" :title="open ? undefined : t('Open the workspace first')" @click="leave(false)">Leave</button></span>
    </div>
  </SettingsCard>
</template>

<style scoped>
.team-settings__state {
  color: var(--ink-3);
  font-size: var(--fs-base);
}
.team-settings__problem {
  color: var(--err-ink);
}
</style>
