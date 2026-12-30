<script setup lang="ts">
// What others have done with an open task that is on this computer, and that the person
// has to know before they go on.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task } from '../api/types';
import { t } from '../i18n';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { titleOf } from './board';
import { whoHas } from './here';
import { teamTaskLink, useTeamStore } from './team';

const props = defineProps<{ task: Task }>();
const team = useTeamStore();

const by = computed(() => (props.task.shared?.changed_by && team.board ? titleOf(team.board.view, props.task.shared.changed_by) : t('Someone')));
const who = computed(() => whoHas(props.task, team));
const seeing = useAction(() => call('POST /tasks/{id}/seen', { id: props.task.id }), { failed: t('The change was not marked as read.') });
</script>

<template>
  <div v-if="task.shared?.left" class="team-news" role="status">
    <AppIcon name="team" :size="14" />
    <p><strong>{{ who ? t('{0} took over this task.', who) : t('This task is no longer assigned to you.') }}</strong> Your work stays here until you delete it.</p>
    <RouterLink v-if="team.find(task.shared.id)" class="btn quiet" :to="teamTaskLink(task.shared.id)" aria-label="Open on the team board">Open</RouterLink>
  </div>
  <div v-else-if="task.shared?.changed_by" class="team-news" role="status">
    <AppIcon name="team" :size="14" />
    <p><strong>{{ by }} edited this task.</strong> Automation is paused until you mark it as read.</p>
    <button type="button" class="btn quiet lead" :disabled="seeing.busy()" @click="seeing.run()">Mark as read</button>
  </div>
</template>

<style scoped src="./news.css"></style>
