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
      <p v-if="team.state === 'asking'">The server of your team is asked for the board. This computer first shows that you can read its repositories.</p>
      <p v-else-if="team.state === 'away'"><strong>The server of your team does not answer.</strong> You see what it said last. Your own tasks go on.</p>
      <template v-else>
        <p v-if="team.state === 'gone'"><strong>{{ team.name ? `The board ${team.name}` : 'The board of the team' }} is not there any more.</strong> It was taken down, or you cannot read one of its repositories now. Your own tasks are still here.</p>
        <p v-else><strong>This computer is not connected with the server of this board.</strong> Your own tasks are still here.</p>
        <button type="button" class="btn quiet lead" :disabled="busy()" @click="leave(false)">Keep them as mine</button>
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
