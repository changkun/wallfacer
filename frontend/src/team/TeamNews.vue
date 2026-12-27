<script setup lang="ts">
// What others have done with an open task that is on this computer, and that the person
// has to know before they go on.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { api } from '../api/client';
import type { Task } from '../api/types';
import { inWorkspace } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { titleOf } from './board';
import { whoHas } from './here';
import { teamTaskLink, useTeamStore } from './team';

const props = defineProps<{ task: Task }>();
const team = useTeamStore();

const by = computed(() => (props.task.shared?.changed_by && team.board ? titleOf(team.board.view, props.task.shared.changed_by) : 'Somebody'));
const who = computed(() => whoHas(props.task, team));
const seeing = useAction(() => api('POST', inWorkspace(`/tasks/${props.task.id}/seen`)), { failed: 'It still counts as unread.' });
</script>

<template>
  <div v-if="task.shared?.left" class="team-news" role="status">
    <AppIcon name="team" :size="14" />
    <p><strong>{{ who ? `${who} has this task now.` : 'This task is not yours any more.' }}</strong> No agent goes on with it here. What was done here stays until you delete it.</p>
    <RouterLink v-if="team.find(task.shared.id)" class="btn quiet" :to="teamTaskLink(task.shared.id)">Open theirs</RouterLink>
  </div>
  <div v-else-if="task.shared?.changed_by" class="team-news" role="status">
    <AppIcon name="team" :size="14" />
    <p><strong>{{ by }} has changed the text.</strong> The automation waits until you have read it.</p>
    <button type="button" class="btn quiet lead" :disabled="seeing.busy()" @click="seeing.run()">I have read it</button>
  </div>
</template>

<style scoped src="./news.css"></style>
