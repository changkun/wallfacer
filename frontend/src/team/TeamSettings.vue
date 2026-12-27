<script setup lang="ts">
// What the team of the person has to do with a workspace: it shares its board, or can. Only
// with a server that this computer has joined is there anybody to share it with.
import { computed } from 'vue';
import { api } from '../api/client';
import type { CoordinationStatus, Workspace } from '../api/types';
import { inWorkspace } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import BoardRows from './BoardRows.vue';
import { useLeavingBoard } from './leave';
import { useTeamStore } from './team';

const props = defineProps<{ workspace: Workspace; /** It is the one that this tab shows. */ open: boolean; busy: boolean }>();
/** The workspace is not to be shown any more to those who only look. */
const emit = defineEmits<{ hide: [] }>();

const team = useTeamStore();
const workspaces = useWorkspacesStore();
const dialog = useDialogStore();
const { leave, busy: leaving } = useLeavingBoard();

const joined = useResource(async (signal) => (await api<CoordinationStatus>('GET', '/api/coordination/status', undefined, signal)).joined ?? null);
const board = computed(() => (props.open && props.workspace.team_board ? team.board : null));

const sharing = useAction(async () => { await workspaces.put(await api<Workspace>('POST', inWorkspace('/team'), {})); }, { failed: 'The board is not shared.', inline: true });
async function share() {
  const { organization, server } = joined.data.value!;
  const sure = await dialog.confirm({
    title: `Share this board with ${organization}?`,
    message: `Members who can read all of its repositories see the open tasks, write new ones and take those that nobody has. For that, the text of the tasks, the files that go with it and what is said about them are stored on ${server}. `
      + 'Code, changes, notes and what agents say stay on this computer. So do the tasks that are finished.',
    confirmLabel: 'Share the board',
  });
  if (sure) await sharing.run();
}
const down = (answer: unknown) => workspaces.put(answer as Workspace);
</script>

<template>
  <section v-if="workspace.team_board || joined.data.value || joined.error.value" aria-label="Team">
    <h3 class="team-settings__title">Team</h3>
    <div class="card"><div class="rows">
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
      <LoadState v-else v-slot="{ value }" :of="joined" :lines="1" failed="Whether you can share this board could not be loaded.">
        <div v-if="value" class="row">
          <span class="row-main">
            <span class="row-title">Share this board with {{ value.organization }}</span>
            <span class="row-help">One board for all who can read its repositories: everybody writes tasks, takes them, and sees who does what. The agents of each work on their own computer.</span>
            <span v-if="sharing.error.value" class="row-help team-settings__problem" role="alert">{{ sharing.error.value }}</span>
          </span>
          <span class="row-end"><button type="button" class="btn ghost" :disabled="!open || sharing.busy()" :title="open ? undefined : 'Open the workspace first'" @click="share">{{ sharing.busy() ? 'Sharing…' : 'Share…' }}</button></span>
        </div>
        <div v-if="workspace.shown" class="row">
          <span class="row-main">
            <span class="row-title">{{ value?.organization ?? 'Your organization' }} sees it without sharing it</span>
            <span class="row-help">Members who can read its repositories see the title and the state of each task, and cannot change anything.</span>
          </span>
          <span class="row-end"><button type="button" class="btn ghost" :disabled="busy" @click="emit('hide')">Stop showing it</button></span>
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
