<script setup lang="ts">
// One change on the branch of a repository: the task that it is the work of, what it does to
// the files, and beside it who accepted it and what its checks say.
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import MarkdownFile from '../files/MarkdownFile.vue';
import { isMarkdown } from '../files/markdownPage';
import { t, tn } from '../i18n';
import { ago } from '../lib/format';
import { fileLink, SHIPPING, taskLink } from '../lib/links';
import { pathIn } from '../lib/paths';
import { useNow } from '../lib/useNow';
import { call } from '../stores/call';
import { fileKey, parseDiff, type DiffFile } from '../task/open/diff';
import DiffFileView from '../task/open/DiffFileView.vue';
import { useOneThing } from '../ui/bar';
import LoadState from '../ui/LoadState.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';
import CommitChecks from './CommitChecks.vue';
import CommitTasks from './CommitTasks.vue';
import RecordEntries from './RecordEntries.vue';
import { useShippingStore } from './state';

useOneThing(() => ({ label: t('Shipping'), to: SHIPPING, over: true }));
const route = useRoute();
const router = useRouter();
const now = useNow();
const folder = computed(() => String(route.query.folder ?? ''));
const commit = computed(() => String(route.query.commit ?? ''));
const change = useResource(
  (signal) => call('GET /shipping/commit', { query: { folder: folder.value, commit: commit.value }, signal }),
  { forgetOn: [folder, commit] },
);
// Its page on the host, and whether that can be asked for the checks.
const { page } = useShippingStore();
const repository = computed(() => page.data.value?.repositories.find((r) => r.folder === folder.value));

const files = computed(() => parseDiff(change.data.value?.patch ?? ''));
/** A new text is there to be read, unless the end of it is missing here. */
const isToRead = (file: DiffFile) => file.change === 'added' && isMarkdown(file.path) && !(change.data.value?.cut && file === files.value.at(-1));
const textOf = (file: DiffFile) => file.lines.filter((line) => line.kind === 'add').map((line) => line.text).join('\n');
const about = computed(() => {
  const is = change.data.value;
  if (!is) return '';
  return [
    t('{0}, {1}', is.author, ago(is.at, now.value)), is.release || t('not released'), is.commits > 1 && tn(is.commits, '{0} commit', '{0} commits'),
    files.value.length > 1 && tn(files.value.length, '{0} file', '{0} files'),
  ].filter(Boolean).join(' · ');
});
/** The one task that it is the work of, where the page has its name already: a button leads there, and no line repeats it. */
const own = computed(() => {
  const { tasks = [], entries = [], title } = change.data.value ?? {};
  return tasks.length === 1 && entries.length < 2 && tasks[0].title === title ? tasks[0].id : '';
});
</script>

<template>
  <PageFrame width="text" :title="change.data.value?.title ?? t('Commit {0}', commit.slice(0, 8))" :description="about">
    <template #actions>
      <RouterLink v-if="own" class="btn quiet lead" :to="taskLink(own)">Task</RouterLink>
      <a v-if="repository?.url" class="btn quiet" :href="`${repository.url}/commit/${commit}`" target="_blank" rel="noopener">{{ commit.slice(0, 8) }} on GitHub</a>
    </template>
    <LoadState :of="change" failed="The change could not be loaded.">
      <template #default="{ value }">
        <div class="change">
          <div class="change__files">
            <CommitTasks v-if="!own && (value.entries.length || value.tasks.length)" :entries="value.entries" :tasks="value.tasks" />
            <DiffFileView
              v-for="file in files" :key="fileKey(file)" :file="file" :several="files.length > 1" :folded="files.length > 1"
              :whole="file.change === 'deleted' ? undefined : fileLink(pathIn(folder, file.path))"
            >
              <template v-if="isToRead(file)" #read>
                <MarkdownFile class="change__read" :text="textOf(file)" :folder="folder" :path="pathIn(folder, file.path)" @open="router.push(fileLink($event))" />
              </template>
            </DiffFileView>
            <p v-if="!files.length" class="change__none">No files changed.</p>
            <p v-else-if="value.cut" class="change__none">The rest is too large to show.</p>
            <div v-if="value.text" class="change__text"><MarkdownText :text="value.text" /></div>
          </div>
          <aside v-if="value.entries.length || repository?.known_at" class="change__side">
            <section v-if="value.entries.length" :aria-label="t('Record', { as: 'what happened' })"><RecordEntries :entries="value.entries" /></section>
            <section v-if="repository?.known_at" aria-label="Checks">
              <h2>Checks</h2>
              <CommitChecks :folder="folder" :commit="commit" />
            </section>
          </aside>
        </div>
      </template>
    </LoadState>
  </PageFrame>
</template>

<style scoped>
.change {
  display: flex;
  align-items: flex-start;
  gap: 40px;
}
.change__side {
  position: sticky;
  top: 16px;
  flex: 0 1 300px;
  display: grid;
  gap: 18px;
  min-width: 240px;
  font-size: var(--fs-base);
}
.change__side h2 {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  line-height: var(--h-control);
}
.change__side section {
  display: grid;
  min-width: 0;
}
.change__files {
  flex: 1;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 10px;
  min-width: 0;
}
.change__text {
  padding-top: 6px;
  font-size: var(--fs-base);
}
.change__files .change__read {
  padding: 16px 20px 20px;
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
    flex: none;
  }
}
</style>
