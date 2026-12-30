<script setup lang="ts">
// Says over the board of a workspace why that of the team is not up to date, or not there.
import AppIcon from '../ui/AppIcon.vue';
import { useLeavingBoard } from './leave';
import { useTeamStore } from './team';

const team = useTeamStore();
const { leave, busy } = useLeavingBoard();
</script>

<template>
  <div v-if="team.state && team.state !== 'here'" class="team-standing">
    <div class="team-news" role="status">
      <AppIcon name="team" :size="14" />
      <p v-if="team.state === 'asking'">Loading the team board…</p>
      <p v-else-if="team.state === 'away'"><strong>The team server is not responding.</strong> The board may be out of date. Your own tasks keep running.</p>
      <template v-else>
        <p v-if="team.state === 'gone'"><strong>{{ team.name ? t('The board {0} is no longer available.', team.name) : t('The team board is no longer available.') }}</strong> It was deleted, or you lost access to one of its repositories. Your own tasks are still here.</p>
        <p v-else><strong>This computer is not connected to the server of this board.</strong> Your own tasks are still here.</p>
        <button type="button" class="btn quiet lead" :disabled="busy()" aria-label="Leave board" @click="leave(false)">Leave</button>
      </template>
    </div>
  </div>
</template>

<style scoped src="./news.css"></style>
<style scoped>
.team-standing {
  padding: var(--sp-4) var(--sp-5) 0;
}
</style>
