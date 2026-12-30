<script setup lang="ts">
// The files that tasks changed last, below the task that each of them is the work of.
import { computed, ref } from 'vue';
import { ago, dateTime } from '../lib/format';
import { taskLink } from '../lib/links';
import { basename } from '../lib/paths';
import { useNow } from '../lib/useNow';
import { useEditorTabsStore } from './editorTabs';
import EntryRow from './EntryRow.vue';
import { pathOf, useTouchedStore } from './touched';

const touched = useTouchedStore();
const tabs = useEditorTabsStore();
const now = useNow();

/** Of the tasks, and of the files of each. */
const FEW = 3;
const all = ref(false);
const shown = computed(() => (all.value ? touched.works : touched.works.slice(0, FEW)));
const more = computed(() => touched.works.length > FEW || touched.works.some((work) => work.files.length > FEW));
</script>

<template>
  <section class="touched" aria-labelledby="files-touched">
    <h2 id="files-touched">{{ t('Changed', { as: 'files' }) }}</h2>
    <div v-for="work in shown" :key="work.task.id" class="touched__work">
      <h3>
        <RouterLink :to="taskLink(work.task.id)" :title="work.task.title">{{ work.task.title }}</RouterLink>
        <time :title="dateTime(work.at, now)">{{ ago(work.at, now) }}</time>
      </h3>
      <EntryRow
        v-for="file in all ? work.files : work.files.slice(0, FEW)" :key="pathOf(file)" :name="basename(file.path)" :fact="touched.placeOf(file)"
        :edited="tabs.isDirty(pathOf(file))" :title="pathOf(file)" @click="tabs.openFile(file.folder, pathOf(file))"
      />
    </div>
    <button v-if="more" type="button" class="btn quiet at-edge" @click="all = !all">{{ all ? t('Less') : t('More') }}</button>
  </section>
</template>

<style scoped>
.touched__work + .touched__work {
  margin-top: 12px;
}
h3 {
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin: 0;
  color: var(--ink-3);
  font-size: var(--fs-base);
  font-weight: 400;
  line-height: var(--h-control);
}
h3 > a {
  overflow: hidden;
  color: var(--ink-2);
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
}
h3 > a:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}
time {
  flex: none;
  font-size: var(--fs-sm);
}
.btn {
  margin-top: 4px;
}
</style>
