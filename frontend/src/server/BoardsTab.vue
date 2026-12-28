<script setup lang="ts">
// The boards that the members share and that this person sees, one at a time, and what
// members show of their own ones.
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { SharedBoard as Board } from '../api/types';
import AppSelect from '../ui/AppSelect.vue';
import { keepFresh } from '../ui/keepFresh';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { useProfileStore } from './profile';
import { shortRepository } from '../team/board';
import SharedBoard from './SharedBoard.vue';
import ShownBoard from './ShownBoard.vue';
import { useShownBoard } from './shownBoard';
import { SHOWN } from './shownTask';

const props = defineProps<{ org: string; organization: string }>();
const profile = useProfileStore();
const route = useRoute();
const router = useRouter();
const address = window.location.origin;

const boards = useResource(async (signal) => (await profile.ask<{ boards: Board[] }>('GET', `/api/o/${props.org}/boards`, undefined, signal)).boards);
// One comes by itself once a computer has shown that the person can read the code, and the names change.
keepFresh(boards, () => true);
const shown = useShownBoard(props.org);

// A link to a task that names no board is from the time when there was one alone.
const named = computed(() => route.query.board ?? (route.query.task ? SHOWN : undefined));
// One that is open stays, also when the last computer goes away that shows something.
const offersShown = computed(() => named.value === SHOWN || !!shown.data.value?.workspaces.length);
const choices = computed(() => [
  ...[...boards.data.value ?? []].sort((a, b) => a.name.localeCompare(b.name)).map((b) => ({ value: b.id, label: b.name, hint: b.repositories?.map(shortRepository).join(', ') })),
  ...(offersShown.value ? [{ value: SHOWN, label: 'Boards of members', hint: 'What members show of their own' }] : []),
]);
const chosen = computed(() => (choices.value.find((c) => c.value === named.value) ?? choices.value[0])?.value ?? '');
const choose = (board: string) => router.replace({ query: { board } });
</script>

<template>
  <LoadState :of="boards" failed="The boards could not be loaded.">
    <LoadState v-if="!chosen || chosen === SHOWN" v-slot="{ value }" :of="shown" failed="The boards of the members could not be loaded.">
      <ShownBoard v-if="chosen" :org="org" :organization="organization" :team="value">
        <AppSelect v-if="choices.length > 1" :model-value="chosen" :options="choices" aria-label="Board" small @update:model-value="choose" />
      </ShownBoard>
      <div v-else class="team-none">
        <p>There is no board here that you can see.</p>
        <p class="team-none__how">
          A board is for the members who can read its repositories. To connect your computer, open Settings › Organizations in Wallfacer on it, and enter <code>{{ address }}</code>. You see the boards whose repositories are in a workspace on it.
          To share your own, open the settings of its workspace and press “Share…” there.
        </p>
      </div>
    </LoadState>
    <SharedBoard v-else :id="chosen" :key="chosen" :org="org" @gone="boards.reload()">
      <AppSelect :model-value="chosen" :options="choices" aria-label="Board" small @update:model-value="choose" />
    </SharedBoard>
  </LoadState>
</template>

<style scoped>
.team-none {
  max-width: 620px;
  line-height: 1.5;
}
.team-none > p {
  margin: 0 0 8px;
}
.team-none__how {
  color: var(--ink-3);
  overflow-wrap: anywhere;
}
</style>
