<script setup lang="ts">
// Opens a pull request for the task's branch by hand. A task whose folders are not
// on GitHub shows nothing.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { api, ApiError } from '../../api/client';
import type { Task } from '../../api/types';
import type { TaskPullRequest } from '../../api/types.gen';
import { useAction } from '../../ui/action';
import AppIcon from '../../ui/AppIcon.vue';
import CopyButton from '../../ui/CopyButton.vue';
import LoadState from '../../ui/LoadState.vue';
import { useResource } from '../../ui/resource';
import { loadPull } from '../pull';
import { inWorkspace } from '../../stores/openWorkspace';

const props = defineProps<{ task: Task }>();
const emit = defineEmits<{ opened: [] }>();

const UNCONNECTED = new Set(['github_no_app', 'github_not_connected', 'github_connection_ended']);
const NONE: TaskPullRequest = { repository: '', branch: '', branch_on_github: false, pull_request: null };
const pull = useResource<TaskPullRequest | 'not connected'>(async (signal) => {
  if (!props.task.branch_name) return NONE;
  try {
    return await loadPull(props.task.id, signal);
  } catch (e) {
    if (e instanceof ApiError && UNCONNECTED.has(e.code)) return 'not connected';
    throw e;
  }
}, { reloadOn: [() => props.task.branch_name, () => props.task.status] });

const state = computed(() => (pull.data.value === 'not connected' ? null : pull.data.value));
// What is done has been merged into the base branch, which leaves nothing to propose.
const offered = computed(() => !!state.value?.repository && !state.value.pull_request && ['waiting', 'failed'].includes(props.task.status));
const shown = computed(() => pull.data.value === 'not connected' || offered.value || !!pull.error.value);

const creating = useAction(() => api('POST', inWorkspace(`/tasks/${props.task.id}/pr`), {}), { failed: 'No pull request was opened.', inline: true });
async function create() {
  if (await creating.run()) emit('opened');
}

const push = computed(() => `git push origin ${state.value?.branch}`);
</script>

<template>
  <section v-if="shown" class="pull">
    <h3>Pull request</h3>
    <p v-if="pull.data.value === 'not connected'" class="pull__quiet">Connect GitHub under <RouterLink class="link" to="/settings">Settings</RouterLink> to open one from here.</p>
    <LoadState v-else :of="pull" failed="The pull request could not be looked up.">
      <template #default>
        <template v-if="!state?.branch_on_github">
          <p class="pull__quiet">To open one, push the branch of the task first, from the folder of the project:</p>
          <div class="pull__command"><code>{{ push }}</code><CopyButton :text="push" label="Copy the command" /></div>
          <button type="button" class="btn quiet" :disabled="pull.loading.value" @click="pull.reload()">{{ pull.loading.value ? 'Looking…' : 'Look again' }}</button>
        </template>
        <button v-else type="button" class="btn quiet" :disabled="creating.busy()" @click="create"><AppIcon name="pull" :size="12" /> {{ creating.busy() ? 'Opening…' : 'Open a pull request' }}</button>
      </template>
    </LoadState>
    <p v-if="creating.error.value" class="pull__error" role="alert">{{ creating.error.value }}</p>
  </section>
</template>

<style scoped>
.pull {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
}
h3 {
  margin: 0;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
.pull__quiet,
.pull__error {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.pull__command {
  display: flex;
  align-items: center;
  gap: 4px;
  max-width: 100%;
  padding: 2px 4px 2px 8px;
  border-radius: var(--r-xs);
  background: var(--bg-sunk);
}
.pull__command > code {
  min-width: 0;
  font: 11.5px / 1.5 var(--font-mono);
  overflow-wrap: anywhere;
}
.pull__error {
  color: var(--err-ink);
}
</style>
