<script setup lang="ts">
// Begins a task with an issue of a tracker: a list of the open ones, or any that the person
// names. What is written in it goes into the prompt, where they read it before an agent does.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { IssueList, TaskAbout } from '../api/types.gen';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useIsAtFoot } from '../ui/foot';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SearchList from '../ui/SearchList.vue';
import { addressIn, choices, isClosable, issueQuery, missing, notConnected, placesOf } from './issues';

const about = defineModel<TaskAbout | null>('about', { required: true });
const prompt = defineModel<string>('prompt', { required: true });

const workspace = useOpenWorkspaceStore();
const places = computed(() => placesOf(workspace.state));

const open = ref(false);
function show() {
  taking.clearError();
  open.value = true;
}
/** There it is one of what the field can add, and is opened by whoever draws that menu. */
const atFoot = useIsAtFoot();
defineExpose({ show });
const words = ref('');
const anchor = ref<HTMLElement | null>(null);

// Asked for with each opening. Until the answer is there, the one before is shown.
let last: IssueList | undefined;
const connected = ref(true);
const issues = useResource(async (signal) => {
  if (!open.value) return last;
  try {
    last = await call('GET /issues', { signal });
    connected.value = true;
  } catch (e) {
    connected.value = !notConnected(e);
    if (connected.value) throw e;
    last = undefined;
  }
  return last;
}, { reloadOn: [open] });
const list = issues.data;
const found = computed(() => (connected.value ? choices(list.value?.issues ?? [], words.value, places.value) : []));

const taking = useAction(async (which: string) => {
  const issue = await call('GET /issues/text', { query: issueQuery(which) });
  // The address alone was only there to be replaced.
  const written = addressIn(prompt.value, places.value) ? '' : prompt.value.trim();
  prompt.value = [written, issue.prompt].filter(Boolean).join('\n\n');
  about.value = { ...issue.about, closes: isClosable(issue.about, places.value) };
  open.value = false;
}, { failed: 'The issue could not be loaded.', inline: true });

/** The address of an issue, when that is all that is written. */
const pasted = computed(() => addressIn(prompt.value, places.value));
</script>

<template>
  <span ref="anchor" class="issue-picker">
    <button v-if="pasted" type="button" class="btn quiet" aria-label="Import issue" :disabled="taking.busy()" @click="taking.run(pasted)">{{ taking.busy() ? 'Loading…' : 'Import' }}</button>
    <button v-else-if="!atFoot" type="button" class="btn quiet" aria-label="From issue" aria-haspopup="listbox" :aria-expanded="open" @click="open ? open = false : show()"><AppIcon name="issue" :size="14" /> Issue</button>
  </span>
  <p v-if="taking.error.value && !open" class="issue-picker__error" role="alert">{{ taking.error.value }}</p>
  <SearchList v-model:open="open" v-model:words="words" wide :anchor="anchor" :items="found" label="Find an issue" placeholder="Search, #123 or link" list-label="Issues" @choose="taking.run($event.key)">
    <template #row="{ item }">
      <span class="issue-list__name">{{ item.name }}</span>
      <span class="issue-list__title">{{ item.title }}</span>
      <span class="issue-list__quiet">
        <template v-if="item.note?.task">Already a task</template>
        <template v-else-if="item.note?.mine">Yours</template>
        <template v-else-if="item.note">{{ item.note.author }}</template>
      </span>
    </template>
    <p v-if="taking.busy()" class="issue-list__none" role="status"><AppIcon name="spinner" /> Loading issue…</p>
    <p v-else-if="taking.error.value" class="issue-picker__error issue-list__none" role="alert">{{ taking.error.value }}</p>
    <p v-if="!connected" class="issue-list__none"><RouterLink class="link" to="/settings?tab=github">Connect GitHub</RouterLink> to see its issues.</p>
    <LoadState v-else :of="issues" failed="The issues could not be loaded.">
      <template #default>
        <p v-if="!found.length" class="issue-list__none">{{ words ? 'No matching issues.' : 'No open issues.' }}</p>
        <p v-for="unread in list?.unread" :key="unread.tracker + unread.code" class="issue-list__none">{{ missing(unread) }}</p>
      </template>
    </LoadState>
  </SearchList>
</template>

<style scoped>
.issue-picker {
  display: inline-flex;
}
.issue-picker__error {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
.issue-list__name,
.issue-list__quiet {
  flex: none;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.issue-list__name {
  font-variant-numeric: tabular-nums;
}
.issue-list__title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.issue-list__none {
  display: flex;
  gap: 6px;
  margin: 0;
  padding: 6px 8px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
