<script setup lang="ts">
// Accepts the work of the task for a pull request, where it would land in another way.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task } from '../../api/types';
import type { TaskPullRequest } from '../../api/types.gen';
import AppIcon from '../../ui/AppIcon.vue';
import LoadState from '../../ui/LoadState.vue';
import { useResource } from '../../ui/resource';
import { useTaskActions } from '../actions';
import { notConnected } from '../issues';
import { loadPull } from '../pull';

const props = defineProps<{ task: Task }>();

const NONE: TaskPullRequest = { repository: '', branch: '', offered: false, pull_request: null };
const pull = useResource<TaskPullRequest | 'not connected'>(async (signal) => {
  if (!props.task.branch_name) return NONE;
  try {
    return await loadPull(props.task.id, signal);
  } catch (e) {
    if (notConnected(e)) return 'not connected';
    throw e;
  }
}, { reloadOn: [() => props.task.branch_name, () => props.task.status] });

const connected = computed(() => pull.data.value !== 'not connected');
const offered = computed(() => pull.data.value !== 'not connected' && !!pull.data.value?.offered && props.task.status === 'waiting');
const { run, busy } = useTaskActions();
</script>

<template>
  <section v-if="!connected || offered || pull.error.value" class="pull">
    <p v-if="!connected" class="pull__quiet">Connect GitHub under <RouterLink class="link" to="/settings?tab=github">Settings</RouterLink> to open a pull request from here.</p>
    <LoadState v-else :of="pull" :lines="1" failed="The pull request could not be looked up.">
      <template #default>
        <button type="button" class="btn quiet" title="Accept the work, so that it lands by a pull request" :disabled="busy(task)" @click="run(task, 'done', { pull_request: true })">
          <AppIcon name="pull" :size="13" /> Open a pull request
        </button>
      </template>
    </LoadState>
  </section>
</template>

<style scoped>
/* The words of the button stand on the edge of the text below. */
.pull > .btn {
  margin-left: -8px;
}
.pull__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
