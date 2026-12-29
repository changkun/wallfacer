<script setup lang="ts">
// To whom a workspace belongs, and what others have of it: its board is shared, or can be. Only
// with an organization that this computer has joined is there anybody to share it with.
import { computed } from 'vue';
import type { Workspace } from '../api/types';
import { call } from '../stores/call';
import { ONLY_YOU, useOrganizationsStore } from '../stores/organizations';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import { useDialogStore } from '../ui/dialog';
import LoadState from '../ui/LoadState.vue';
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
const owners = computed(() => [...organizations.list, ONLY_YOU].map((o) => ({ value: o.id, label: o.name })));
const consequence = computed(() => {
  if (props.workspace.team_board) return 'Cannot be changed while a team board is open.';
  return organization.value ? 'Its rules apply here, and its members see comments on specs.' : 'Only you can see this workspace.';
});
const board = computed(() => (props.open && props.workspace.team_board ? team.board : null));

const sharing = useAction(async () => { await workspaces.put(await call('POST /team', { body: {} })); }, { failed: 'The board is not shared.', inline: true });
async function share({ name, server }: { name: string; server: string }) {
  const sure = await dialog.confirm({
    title: `Share this board with ${name}?`,
    message: `Members who can read all of its repositories can see open tasks, add tasks and take unassigned ones. Task texts, attached files and messages are stored on ${server}. `
      + 'Code, notes, agent conversations and finished tasks stay on this computer.',
    confirmLabel: 'Share board',
  });
  if (sure) await sharing.run();
}
const down = (now: Workspace | null) => now && workspaces.put(now);
</script>

<template>
  <section v-if="workspace.team_board || organizations.list.length || organizations.here.error.value" aria-label="Team">
    <h3 class="team-settings__title">Team</h3>
    <div class="card"><div class="rows">
      <div v-if="organizations.list.length" class="row">
        <span class="row-main">
          <span class="row-title">Owner</span>
          <span class="row-help">{{ consequence }}</span>
        </span>
        <span class="row-end">
          <AppSelect
            :model-value="workspace.organization" :options="owners" aria-label="Owner" :disabled="!!workspace.team_board || busy('organization')"
            @update:model-value="emit('save', { organization: $event })"
          />
        </span>
      </div>
      <template v-if="workspace.team_board">
        <BoardRows v-if="board" :board="board" @down="down" />
        <div class="row">
          <span class="row-main">
            <span class="row-title">{{ board ? 'Leave team board' : 'Team board' }}</span>
            <span class="row-help">{{ !open ? 'Open the workspace to leave the board.' : board ? 'Your open tasks become unassigned on the board.' : 'The board is not available.' }}</span>
          </span>
          <span v-if="open" class="row-end"><button type="button" class="btn ghost" :disabled="leaving()" @click="leave(!!board)">Leave{{ board ? '…' : '' }}</button></span>
        </div>
      </template>
      <LoadState v-else :of="organizations.here" :lines="1" failed="The team settings could not be loaded.">
        <div v-if="organization" class="row">
          <span class="row-main">
            <span class="row-title">Share this board with {{ organization.name }}</span>
            <span class="row-help">Everyone who can read its repositories can add and take tasks. Agents run on each member's own computer.</span>
            <span v-if="sharing.error.value" class="row-help team-settings__problem" role="alert">{{ sharing.error.value }}</span>
          </span>
          <span class="row-end"><button type="button" class="btn ghost" :disabled="!open || sharing.busy()" :title="open ? undefined : 'Open the workspace first'" @click="share(organization)">{{ sharing.busy() ? 'Sharing…' : 'Share…' }}</button></span>
        </div>
        <div v-if="organization && workspace.shown" class="row">
          <span class="row-main">
            <span class="row-title">Visible to {{ organization.name }}</span>
            <span class="row-help">Members who can read its repositories can see task titles and states.</span>
          </span>
          <span class="row-end"><button type="button" class="btn ghost" :disabled="busy('shown')" @click="emit('save', { shown: false })">Hide</button></span>
        </div>
      </LoadState>
    </div></div>
  </section>
</template>

<style scoped>
.team-settings__title {
  margin: 16px 0 8px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.team-settings__problem {
  color: var(--err-ink);
}
</style>
