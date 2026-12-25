<script setup lang="ts">
// The pull request of the task's branch: opens one, or shows it and comments on
// it. A task whose folders are not on GitHub shows nothing.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import { api, ApiError } from '../../api/client';
import type { Task } from '../../api/types';
import type { TaskPull, TaskPullRequest } from '../../api/types.gen';
import { useAction } from '../../ui/action';
import AppIcon from '../../ui/AppIcon.vue';
import CopyButton from '../../ui/CopyButton.vue';
import LoadState from '../../ui/LoadState.vue';
import MarkdownField from '../../ui/markdown/MarkdownField.vue';
import { useResource } from '../../ui/resource';
import { loadPull } from '../pull';
import { inWorkspace } from '../../stores/openWorkspace';

const props = defineProps<{ task: Task }>();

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
const current = computed(() => state.value?.pull_request);
// What is done has been merged into the base branch, which leaves nothing to propose.
const offered = computed(() => !!state.value?.repository && ['waiting', 'failed'].includes(props.task.status));
const shown = computed(() => pull.data.value === 'not connected' || !!current.value || offered.value || !!pull.error.value);

const TONE: Record<string, string> = { open: 'ok', merged: 'pub', closed: 'neutral' };
const word = computed(() => (current.value?.draft && current.value.state === 'open' ? 'draft' : current.value?.state));

const creating = useAction(async () => {
  const made = await api<TaskPull>('POST', inWorkspace(`/tasks/${props.task.id}/pr`), {});
  pull.data.value = { ...(state.value ?? NONE), pull_request: made };
}, { failed: 'No pull request was opened.', inline: true });

const push = computed(() => `git push origin ${state.value?.branch}`);

const comment = ref('');
const commenting = useAction(
  () => api('POST', inWorkspace(`/tasks/${props.task.id}/pr/comment`), { body: comment.value.trim() }),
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
          <MarkdownField v-model="comment" class="pull__comment" :rows="2" small label="Comment on the pull request" placeholder="Comment on the pull request">
            <button type="button" class="btn sm pull__post" :disabled="!comment.trim() || commenting.busy()" @click="post">{{ commenting.busy() ? 'Posting…' : 'Post' }}</button>
          </MarkdownField>
        </template>
        <template v-else-if="!state?.branch_on_github">
          <p class="pull__quiet">To open one, push the branch of the task first, from the folder of the project:</p>
          <div class="pull__command"><code>{{ push }}</code><CopyButton :text="push" label="Copy the command" /></div>
          <button type="button" class="btn quiet" :disabled="pull.loading.value" @click="pull.reload()">{{ pull.loading.value ? 'Looking…' : 'Look again' }}</button>
        </template>
        <button v-else type="button" class="btn quiet" :disabled="creating.busy()" @click="creating.run()"><AppIcon name="pull" :size="12" /> {{ creating.busy() ? 'Opening…' : 'Open a pull request' }}</button>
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
.pull__link {
  overflow-wrap: anywhere;
}
.pull__comment {
  width: 100%;
}
.pull__post {
  margin-left: auto;
}
</style>
