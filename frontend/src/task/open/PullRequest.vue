<script setup lang="ts">
// The pull request of the task's branch: opens one, or shows it and comments on
// it. A task whose folders are not on GitHub shows nothing.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import { api, ApiError } from '../../api/client';
import type { Task } from '../../api/types';
import { useAction } from '../../ui/action';
import AppIcon from '../../ui/AppIcon.vue';
import LoadState from '../../ui/LoadState.vue';
import { useResource } from '../../ui/resource';
import { loadPull, type PullState, type TaskPull } from '../pull';

const props = defineProps<{ task: Task }>();

type Loaded = PullState | 'not connected';
const pull = useResource<Loaded>(async (signal) => {
  if (!props.task.branch_name) return { repository: '', pull_request: null };
  try {
    return await loadPull(props.task.id, signal);
  } catch (e) {
    if (e instanceof ApiError && (e.code === 'github_not_connected' || e.code === 'github_connection_ended')) return 'not connected';
    throw e;
  }
}, { reloadOn: [() => props.task.branch_name, () => props.task.status] });

const state = computed(() => (pull.data.value === 'not connected' ? null : pull.data.value));
const current = computed(() => state.value?.pull_request);
// What is done has been merged into the base branch, which leaves nothing to propose.
const offered = computed(() => !!state.value?.repository && ['waiting', 'failed'].includes(props.task.status));
const shown = computed(() => pull.data.value === 'not connected' || !!current.value || offered.value || !!pull.error.value);

const TONE: Record<string, string> = { open: 'ok', merged: 'pub', closed: 'neutral' };
const word = computed(() => (current.value?.draft && current.value.state === 'open' ? 'draft' : current.value?.state));

const creating = useAction(async () => {
  const made = await api<TaskPull>('POST', `/api/tasks/${props.task.id}/pr`, {});
  pull.data.value = { repository: state.value?.repository ?? '', pull_request: made };
}, { failed: 'No pull request was opened.', inline: true });

const comment = ref('');
const commenting = useAction(
  () => api('POST', `/api/tasks/${props.task.id}/pr/comment`, { body: comment.value.trim() }),
  { failed: 'The comment was not posted.', done: 'The comment is on the pull request.', inline: true },
);
async function post() {
  if (await commenting.run()) comment.value = '';
}
const problem = computed(() => creating.error.value || commenting.error.value);
</script>

<template>
  <section v-if="shown" class="pull">
    <h3>Pull request <span v-if="current" class="pill" :class="`pill-${TONE[current.state] ?? 'neutral'}`">{{ word }}</span></h3>
    <p v-if="pull.data.value === 'not connected'" class="pull__quiet">Connect GitHub under <RouterLink class="link" to="/settings">Settings</RouterLink> to open one from here.</p>
    <LoadState v-else :of="pull" failed="The pull request could not be looked up.">
      <template #default>
        <template v-if="current">
          <a v-if="current.html_url" class="link pull__link" :href="current.html_url" target="_blank" rel="noopener">#{{ current.number }} {{ current.title }} <AppIcon name="external" :size="11" /></a>
          <span v-else>#{{ current.number }} {{ current.title }}</span>
          <textarea v-model="comment" class="field" rows="2" placeholder="Comment on the pull request" aria-label="Comment on the pull request" />
          <button type="button" class="btn sm ghost" :disabled="!comment.trim() || commenting.busy()" @click="post">{{ commenting.busy() ? 'Posting…' : 'Post' }}</button>
        </template>
        <button v-else type="button" class="btn sm ghost" :disabled="creating.busy()" @click="creating.run()"><AppIcon name="pull" :size="12" /> {{ creating.busy() ? 'Opening…' : 'Open a pull request' }}</button>
      </template>
    </LoadState>
    <p v-if="problem" class="pull__error" role="alert">{{ problem }}</p>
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
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-3);
}
.pull__quiet,
.pull__error {
  margin: 0;
  font-size: 12px;
  color: var(--ink-3);
}
.pull__error {
  color: var(--err-ink);
}
.pull__link {
  overflow-wrap: anywhere;
}
textarea {
  min-height: 0;
}
</style>
