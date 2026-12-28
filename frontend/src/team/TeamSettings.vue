<script setup lang="ts">
// To whom a workspace belongs, and what others have of it: its board is shared, or can be. Only
// with an organization that this computer has joined is there anybody to share it with.
import { computed } from 'vue';
import { api } from '../api/client';
import type { Workspace } from '../api/types';
import { inWorkspace } from '../stores/openWorkspace';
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
  if (props.workspace.team_board) return 'Fixed while it shows a board of the team.';
  return organization.value ? 'Its rules hold here, and its members see what is said about specs.' : 'Nobody else sees anything of it.';
});
const board = computed(() => (props.open && props.workspace.team_board ? team.board : null));

const sharing = useAction(async () => { await workspaces.put(await api<Workspace>('POST', inWorkspace('/team'), {})); }, { failed: 'The board is not shared.', inline: true });
async function share({ name, server }: { name: string; server: string }) {
  const sure = await dialog.confirm({
    title: `Share this board with ${name}?`,
    message: `Members who can read all of its repositories see the open tasks, write new ones and take those that nobody has. For that, the text of the tasks, the files that go with it and what is said about them are stored on ${server}. `
      + 'Code, changes, notes and what agents say stay on this computer. So do the tasks that are finished.',
    confirmLabel: 'Share the board',
  });
  if (sure) await sharing.run();
}
const down = (answer: unknown) => workspaces.put(answer as Workspace);
</script>

<template>
  <section v-if="workspace.team_board || organizations.list.length || organizations.here.error.value" aria-label="Team">
    <h3 class="team-settings__title">Team</h3>
    <div class="card"><div class="rows">
      <div v-if="organizations.list.length" class="row">
        <span class="row-main">
          <span class="row-title">Belongs to</span>
          <span class="row-help">{{ consequence }}</span>
        </span>
        <span class="row-end">
          <AppSelect
            :model-value="workspace.organization" :options="owners" aria-label="Belongs to" :disabled="!!workspace.team_board || busy('organization')"
            @update:model-value="emit('save', { organization: $event })"
          />
        </span>
      </div>
      <template v-if="workspace.team_board">
        <BoardRows v-if="board" :board="board" @down="down" />
        <div class="row">
          <span class="row-main">
            <span class="row-title">{{ board ? 'Show only your own tasks here' : 'It shows a board of the team' }}</span>
            <span class="row-help">{{ !open ? 'Open the workspace to change that.' : board ? 'The others keep the board, and what you have open goes back to them.' : 'The board is not there at the moment.' }}</span>
          </span>
          <span v-if="open" class="row-end"><button type="button" class="btn ghost" :disabled="leaving()" @click="leave(!!board)">Show only mine{{ board ? '…' : '' }}</button></span>
        </div>
      </template>
      <LoadState v-else :of="organizations.here" :lines="1" failed="Whether you can share this board could not be loaded.">
        <div v-if="organization" class="row">
          <span class="row-main">
            <span class="row-title">Share this board with {{ organization.name }}</span>
            <span class="row-help">One board for all who can read its repositories: everybody writes tasks, takes them, and sees who does what. The agents of each work on their own computer.</span>
            <span v-if="sharing.error.value" class="row-help team-settings__problem" role="alert">{{ sharing.error.value }}</span>
          </span>
          <span class="row-end"><button type="button" class="btn ghost" :disabled="!open || sharing.busy()" :title="open ? undefined : 'Open the workspace first'" @click="share(organization)">{{ sharing.busy() ? 'Sharing…' : 'Share…' }}</button></span>
        </div>
        <div v-if="organization && workspace.shown" class="row">
          <span class="row-main">
            <span class="row-title">{{ organization.name }} sees it without sharing it</span>
            <span class="row-help">Members who can read its repositories see the title and the state of each task, and cannot change anything.</span>
          </span>
          <span class="row-end"><button type="button" class="btn ghost" :disabled="busy('shown')" @click="emit('save', { shown: false })">Stop showing it</button></span>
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
