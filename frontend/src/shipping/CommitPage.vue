<script setup lang="ts">
// One change on the branch of a repository: what it does to the files, and beside it who
// accepted it and what its checks say.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { ShippedChange } from '../api/types.gen';
import { ago, plural } from '../lib/format';
import { fileLink } from '../lib/links';
import { pathIn } from '../lib/paths';
import { useNow } from '../lib/useNow';
import { inWorkspace } from '../stores/openWorkspace';
import { fileKey, parseDiff } from '../task/open/diff';
import DiffFileView from '../task/open/DiffFileView.vue';
import LoadState from '../ui/LoadState.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';
import CommitChecks from './CommitChecks.vue';
import RecordEntries from './RecordEntries.vue';
import { useShippingStore } from './state';

const route = useRoute();
const now = useNow();
const folder = computed(() => String(route.query.folder ?? ''));
const commit = computed(() => String(route.query.commit ?? ''));
const change = useResource(
  (signal) => api<Full<ShippedChange>>('GET', inWorkspace(`/shipping/commit?${new URLSearchParams({ folder: folder.value, commit: commit.value })}`), undefined, signal),
  { forgetOn: [folder, commit] },
);
// Its page on the host, and whether that can be asked for the checks.
const { page } = useShippingStore();
const repository = computed(() => page.data.value?.repositories.find((r) => r.folder === folder.value));

const files = computed(() => parseDiff(change.data.value?.patch ?? ''));
const sum = (of: 'adds' | 'dels') => files.value.reduce((n, f) => n + f[of], 0);
const about = computed(() => {
  const is = change.data.value;
  if (!is) return '';
  return [
    `${is.author}, ${ago(is.at, now.value)}`, is.release || 'not released', is.commits > 1 && plural(is.commits, 'commit'),
    `${plural(files.value.length, 'file')}, ${plural(sum('adds'), 'line')} added, ${sum('dels')} removed`,
  ].filter(Boolean).join(' · ');
});
</script>

<template>
  <PageFrame width="full" :title="change.data.value?.title ?? `Commit ${commit.slice(0, 8)}`" :description="about">
    <template #actions>
      <a v-if="repository?.url" class="btn quiet" :href="`${repository.url}/commit/${commit}`" target="_blank" rel="noopener">{{ commit.slice(0, 8) }} on GitHub</a>
    </template>
    <LoadState :of="change" failed="The change could not be loaded.">
      <template #default="{ value }">
        <div class="change">
          <aside v-if="value.entries.length || value.tasks.length || repository?.known_at" class="change__side">
            <section v-if="value.entries.length || value.tasks.length" aria-label="Record"><RecordEntries :entries="value.entries" :tasks="value.tasks" /></section>
            <section v-if="repository?.known_at" aria-label="Checks">
              <h2 class="eyebrow">Checks</h2>
              <CommitChecks :folder="folder" :commit="commit" />
            </section>
          </aside>
          <div class="change__files">
            <div v-if="value.text" class="change__text"><MarkdownText :text="value.text" /></div>
            <DiffFileView v-for="file in files" :key="fileKey(file)" :file="file" :whole="file.change === 'deleted' ? undefined : fileLink(pathIn(folder, file.path))" />
            <p v-if="!files.length" class="change__none">It changes no file.</p>
            <p v-else-if="value.cut" class="change__none">The rest is too long to be shown.</p>
          </div>
        </div>
      </template>
    </LoadState>
  </PageFrame>
</template>

<style scoped>
.change {
  display: flex;
  align-items: flex-start;
  gap: 24px;
}
.change__side {
  position: sticky;
  top: 16px;
  order: 1;
  flex: 0 1 300px;
  display: grid;
  gap: 18px;
  min-width: 240px;
  font-size: var(--fs-base);
}
.change__side h2 {
  margin: 0 0 6px;
}
.change__side section {
  display: grid;
  gap: 8px;
  min-width: 0;
}
.change__files {
  flex: 1;
  display: grid;
  gap: 10px;
  min-width: 0;
}
.change__text {
  padding-bottom: 6px;
  font-size: var(--fs-base);
}
.change__none {
  margin: 0;
  color: var(--ink-3);
}
@media (max-width: 1000px) {
  .change {
    flex-direction: column;
    align-items: stretch;
  }
  .change__side {
    position: static;
    order: 0;
    flex: none;
  }
}
</style>
