<script setup lang="ts">
// Begins a task with an issue of a tracker: a row of the sheet with a list of the open ones, or any
// that the person names. What is written in it goes into the prompt, where they read it before an
// agent does. The row is there while somebody chooses, and where the address of one is all that is
// written.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { IssueList, TaskAbout } from '../api/types.gen';
import { t } from '../i18n';
import { TRACKER } from '../lib/labels';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import LogoMark from '../ui/LogoMark.vue';
import { useResource } from '../ui/resource';
import SearchList from '../ui/SearchList.vue';
import { addressIn, choices, isAnyConnected, isClosable, issueQuery, missing, placesOf } from './issues';

const about = defineModel<TaskAbout | null>('about', { required: true });
const prompt = defineModel<string>('prompt', { required: true });

const workspace = useOpenWorkspaceStore();
const places = computed(() => placesOf(workspace.state));

const open = ref(false);
function show() {
  taking.clearError();
  open.value = true;
}
// One of what the text can have, so it is opened by whoever draws that menu.
defineExpose({ show });
const words = ref('');
const anchor = ref<HTMLElement | null>(null);

// Asked for with each opening. Until the answer is there, the one before is shown.
let last: IssueList | undefined;
const issues = useResource(async (signal) => (open.value ? last = await call('GET /issues', { signal }) : last), { reloadOn: [open] });
const list = issues.data;
const connected = computed(() => !list.value || isAnyConnected(list.value, places.value));
const found = computed(() => (connected.value ? choices(list.value?.issues ?? [], words.value, places.value) : []));

const taking = useAction(async (which: string) => {
  const issue = await call('GET /issues/text', { query: issueQuery(which) });
  // The address alone was only there to be replaced.
  const written = addressIn(prompt.value, places.value) ? '' : prompt.value.trim();
  prompt.value = [written, issue.prompt].filter(Boolean).join('\n\n');
  about.value = { ...issue.about, closes: isClosable(issue.about, places.value) };
  open.value = false;
}, { failed: t('The issue could not be loaded.'), inline: true });

/** The address of an issue, when that is all that is written. */
const pasted = computed(() => addressIn(prompt.value, places.value));
</script>

<template>
  <div v-if="open || pasted" ref="anchor" class="option">
    <span class="option__name" aria-hidden="true">Issue</span>
    <button v-if="pasted" type="button" class="btn quiet at-edge" aria-label="Import issue" :disabled="taking.busy()" @click="taking.run(pasted)">{{ taking.busy() ? t('Loading…') : t('Import') }}</button>
    <span v-else class="option__value issue-picker__none">None</span>
  </div>
  <p v-if="taking.error.value && !open" class="sheet-error" role="alert">{{ taking.error.value }}</p>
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
    <LoadState :of="issues" failed="The issues could not be loaded.">
      <template #default>
        <p v-if="!found.length && connected" class="issue-list__none">{{ words ? t('No matching issues.') : t('No open issues.') }}</p>
        <p v-for="unread in list?.unread" :key="unread.tracker + unread.code" class="issue-list__none">{{ missing(unread) }}</p>
        <!-- Whoever has found theirs does not need the other tracker. -->
        <template v-if="!found.length">
          <RouterLink v-for="tracker in list?.unconnected" :key="tracker" class="issue-list__connect" :to="`/settings?tab=${tracker}`"><LogoMark :name="tracker" plain :size="16" /> Connect {{ TRACKER[tracker] }}</RouterLink>
        </template>
      </template>
    </LoadState>
  </SearchList>
</template>

<style scoped>
.issue-picker__none {
  color: var(--ink-3);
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
.issue-list__connect {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: var(--touch);
  padding: 6px 8px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  color: var(--ink);
  text-decoration: none;
}
.issue-list__connect:hover {
  background: var(--bg-hover);
}
</style>
