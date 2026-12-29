<script setup lang="ts">
// Everything else that is known of a task: where it comes from, when it was worked on, and what
// that took. On a phone also what has no room in the line of facts.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { aloneIn, USUAL } from '../../agents/definitions';
import type { TaskRecord } from '../../api/types';
import { orderTags } from '../../board/tagBadge';
import ChatName from '../../chat/ChatName.vue';
import { count, dateTime, tokens } from '../../lib/format';
import { eventLink, taskLink } from '../../lib/links';
import { basename } from '../../lib/paths';
import { useNow } from '../../lib/useNow';
import { PHONE, useMedia } from '../../lib/useSize';
import NoteName from '../../notes/NoteName.vue';
import ProjectOf from '../../projects/ProjectOf.vue';
import { useProjectsStore } from '../../projects/projects';
import { eventTitle } from '../../schedule/entries';
import CommitHash from '../../shipping/CommitHash.vue';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useTaskStore } from '../../stores/tasks';
import { titleOf } from '../../team/board';
import { useTeamStore } from '../../team/team';
import CopyButton from '../../ui/CopyButton.vue';
import { useDependencies } from '../dependencies';
import { issueOutcome, originTitle, placesOf } from '../issues';
import { inputTokens } from '../notes';
import WorkflowLink from './WorkflowLink.vue';

const props = defineProps<{ task: TaskRecord }>();

const workspace = useOpenWorkspaceStore();
const team = useTeamStore();
const waitsFor = useDependencies();
const now = useNow();
const phone = useMedia(PHONE);
const projects = useProjectsStore();
const tasks = useTaskStore();

/** What it has waited for. The others stand above. */
const finished = computed(() => (props.task.status === 'backlog' ? [] : waitsFor(props.task).filter((d) => d.state === 'done' && !d.team)));
// One landing is what the state of the task says already.
const landings = computed(() => {
  const all = props.task.merges ?? [];
  return all.length > (props.task.status === 'done' ? 1 : 0) ? all : [];
});
const usage = computed(() => {
  const u = props.task.usage;
  return { input: inputTokens(u), cached: u.cache_read_input_tokens, output: u.output_tokens };
});
// It is a branch of the working copy, which git finds nowhere else until it is pushed for a pull request.
const pushed = computed(() => (Object.values(props.task.pulls ?? {}).some((p) => !p.merged) ? props.task.branch_name : undefined));
const repositories = computed(() => Object.keys(props.task.worktree_paths ?? {}).map((path) => ({ path, name: basename(path) })));
const reporter = computed(() => {
  const wrote = props.task.shared && team.find(props.task.shared.id)?.reporter;
  return team.board && wrote ? titleOf(team.board.view, wrote) : '';
});
const issue = computed(() => issueOutcome(props.task));

/** What stands in the line of facts on a computer. */
const more = computed(() => {
  if (!phone.value) return null;
  const { flow_id: flow, tags, about } = props.task;
  return {
    workflow: flow === USUAL ? '' : flow, tags: orderTags(tags ?? []).map((t) => t.label),
    about: about && { url: about.url, text: originTitle(about, placesOf(workspace.state)) },
  };
});
</script>

<template>
  <dl class="details">
    <template v-if="more">
      <template v-if="projects.several"><dt>Project</dt><dd><ProjectOf :project="task.project" :work="{ tasks: [task.id] }" @moved="tasks.patch(task.id, { project: $event })" /></dd></template>
      <template v-if="more.workflow"><dt>{{ aloneIn(more.workflow) ? 'Agent' : 'Workflow' }}</dt><dd><WorkflowLink class="link" :workflow="more.workflow" /></dd></template>
      <template v-if="more.tags.length"><dt>Tags</dt><dd>{{ more.tags.join(', ') }}</dd></template>
    </template>
    <template v-if="issue || more?.about">
      <dt>{{ task.about?.kind === 'error' ? 'Error' : 'Issue' }}</dt>
      <dd>
        <a v-if="more?.about?.url" class="link details__line" :href="more.about.url" target="_blank" rel="noopener">{{ more.about.text }}</a>
        <span v-else-if="more?.about" class="details__line">{{ more.about.text }}</span>
        {{ issue }}
      </dd>
    </template>
    <template v-if="finished.length"><dt>Blocked by</dt><dd><RouterLink v-for="d in finished" :key="d.id" class="link details__line" :to="taskLink(d.id)">{{ d.name }}</RouterLink></dd></template>
    <template v-if="task.turns"><dt>Turns</dt><dd>{{ count(task.turns) }}</dd></template>
    <template v-if="usage.input || usage.output">
      <dt>Tokens</dt>
      <dd :title="`${count(usage.input)} input (${count(usage.cached)} cached), ${count(usage.output)} output`">
        {{ tokens(usage.input) }} input<template v-if="usage.cached">, {{ tokens(usage.cached) }} cached</template>, {{ tokens(usage.output) }} output
      </dd>
    </template>
    <template v-if="repositories.length && workspace.folders.length > 1"><dt>{{ repositories.length === 1 ? 'Folder' : 'Folders' }}</dt><dd><span v-for="r in repositories" :key="r.path" class="details__line" :title="r.path">{{ r.name }}</span></dd></template>
    <template v-if="pushed"><dt>Branch</dt><dd class="details__copy"><span :title="pushed">{{ pushed }}</span><CopyButton :text="pushed" label="Copy branch name" /></dd></template>
    <dt>Created</dt><dd>{{ dateTime(task.created_at, now) }}</dd>
    <template v-if="reporter"><dt>Created by</dt><dd>{{ reporter }}</dd></template>
    <template v-if="task.note_id"><dt>Created from</dt><dd><NoteName :id="task.note_id" /></dd></template>
    <template v-else-if="task.from_chat"><dt>Created from</dt><dd><ChatName :id="task.from_chat.chat" /></dd></template>
    <template v-else-if="task.from_event"><dt>Created from</dt><dd><RouterLink class="link" :to="eventLink(task.from_event)">{{ eventTitle(task.from_event) }}</RouterLink></dd></template>
    <template v-if="task.scheduled_at && task.status === 'backlog'"><dt>Starts</dt><dd>{{ dateTime(task.scheduled_at, now) }}</dd></template>
    <template v-if="task.started_at"><dt>Started</dt><dd>{{ dateTime(task.started_at, now) }}</dd></template>
    <template v-if="landings.length"><dt>Merged</dt><dd><span v-for="m in landings" :key="m.at" class="details__line">{{ dateTime(m.at, now) }}<CommitHash v-for="(commit, folder) in m.commits" :key="folder" class="details__hash" :folder="folder" :commit="commit" :title="basename(folder)" /></span></dd></template>
    <dt>Updated</dt><dd>{{ dateTime(task.updated_at, now) }}</dd>
    <dt>ID</dt><dd class="details__copy"><span :title="task.id">{{ task.id.slice(0, 8) }}</span><CopyButton :text="task.id" label="Copy ID" /></dd>
  </dl>
</template>

<style scoped>
.details {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 0 20px;
  align-items: baseline;
  margin: 0;
}
dt,
dd {
  min-width: 0;
  margin: 0;
  padding: 4px 0;
  line-height: 1.45;
}
dt {
  color: var(--ink-3);
  white-space: nowrap;
}
dd {
  overflow-wrap: anywhere;
}
.details__line {
  display: block;
}
.details__hash {
  margin-left: 6px;
}
.details__copy {
  display: flex;
  align-items: center;
  gap: 4px;
}
.details__copy > span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.details__copy > button {
  flex: none;
  margin: -4px 0;
}
@media (max-width: 860px) {
  dd:has(a) {
    padding: 0;
  }
  dd :deep(a) {
    display: block;
    padding: calc((var(--touch) - 1lh) / 2) 0;
  }
}
</style>
