<script setup lang="ts">
// One open file: what it is called, whether it is saved, and its text, or what a
// browser makes of it. When the file was changed by someone else meanwhile, it says
// so and waits for the person to choose.
import { computed, nextTick, ref, watch } from 'vue';
import CommentCard from '../comments/CommentCard.vue';
import CommentForm from '../comments/CommentForm.vue';
import SendComments from '../comments/SendComments.vue';
import { bytes, time } from '../lib/format';
import { basename } from '../lib/paths';
import AppDialog from '../ui/AppDialog.vue';
import AppIcon from '../ui/AppIcon.vue';
import AppSegments from '../ui/AppSegments.vue';
import LoadingLines from '../ui/LoadingLines.vue';
import { hint } from '../ui/shortcuts';
import DiffFileView from '../task/open/DiffFileView.vue';
import CodeEditor from './CodeEditor.vue';
import { compare } from './compare';
import { useEditorTabsStore } from './editorTabs';
import { useFileTreeStore } from './fileTree';
import { useCommentsHere } from './commentsHere';
import PageActions from './PageActions.vue';
import { usePagesStore } from './pages';
import PageView from './PageView.vue';
import PictureView from './PictureView.vue';

const props = defineProps<{ path: string }>();
const tabs = useEditorTabsStore();
const tree = useFileTreeStore();

const tab = computed(() => tabs.find(props.path));
const edited = computed(() => tabs.isDirty(props.path));
const name = computed(() => basename(props.path));

const said = computed(() => {
  const t = tab.value;
  if (t?.state !== 'text') return '';
  if (t.saving) return 'Saving…';
  if (edited.value) return tabs.repositories.includes(t.workspace) ? 'Not saved. Saving also makes a commit.' : 'Not saved';
  return t.savedAt ? `Saved ${time(t.savedAt)}` : '';
});

const pages = usePagesStore();
const page = computed(() => pages.at(props.path));
const isKept = computed(() => !!page.value && pages.isKept(page.value));
const look = ref<'page' | 'source'>('page');
const LOOKS = computed(() => [{ value: 'page', label: page.value && pages.isWebPage(page.value) ? 'Page' : 'Picture' }, { value: 'source', label: 'Source' }] as const);
// A page can be too long for the editor, and a picture has no text.
const asPage = computed(() => page.value && (look.value === 'page' || ['failed', 'binary'].includes(tab.value?.state ?? '')));
// A line, and a place to write in, are only in the source.
watch(() => tabs.wanted, (wanted) => { if (wanted?.path === props.path) look.value = wanted.line ? 'source' : look.value; }, { immediate: true });
watch(() => tab.value?.savedAt, () => { if (page.value) void pages.list.reload(); });

const comparing = ref(false);
const changes = computed(() => (comparing.value && tab.value?.disk ? compare(tree.placeOf(tab.value.workspace, props.path), tab.value.text, tab.value.disk.text) : null));
watch(() => tab.value?.disk, (disk) => { if (!disk) comparing.value = false; });

// The server takes comments on the files of repositories.
const comments = useCommentsHere(tab, () => !edited.value && !tab.value?.disk && !isKept.value);

const editor = ref<InstanceType<typeof CodeEditor> | null>(null);
watch(() => (tabs.wanted?.path === props.path && editor.value ? tabs.wanted : null), async (wanted) => {
  if (!wanted) return;
  tabs.wanted = null;
  await nextTick();
  editor.value?.focus(wanted.line);
  if (wanted.line) comments.open(wanted.line);
}, { immediate: true, flush: 'post' });
</script>

<template>
  <section v-if="tab" class="file-editor" :aria-label="name">
    <header>
      <span class="file-editor__path" :title="tab.path"><bdi v-if="!isKept">{{ tree.placeOf(tab.workspace, tab.path) }}</bdi></span>
      <span class="file-editor__said" role="status">{{ said }}</span>
      <!-- It comes and goes, so it stands before what stays. -->
      <button
        v-if="tab.state === 'text' && (!asPage || edited)" type="button" class="btn sm" :disabled="!edited || tab.saving || !!tab.disk"
        :title="`Save (${hint('save')})`" @click="tabs.save(path)"
      >Save</button>
      <template v-if="page">
        <AppSegments v-if="tab.state === 'text'" v-model="look" compact label="How the file is shown" :options="LOOKS" />
        <PageActions :of="page" />
      </template>
    </header>

    <div v-if="tab.disk" class="file-editor__bar" role="alert">
      <AppIcon name="warning" />
      <p v-if="tab.disk.gone">This file was deleted on disk. {{ edited ? 'What you wrote is only here.' : 'Its text is only here.' }}</p>
      <p v-else>This file was changed on disk while you were editing it. What you wrote is not saved.</p>
      <template v-if="tab.disk.gone">
        <button type="button" class="btn quiet" @click="tabs.close(path)">Close it</button>
        <button type="button" class="btn sm" :disabled="tab.saving" @click="tabs.overwrite(path)">Save it again</button>
      </template>
      <template v-else>
        <button type="button" class="btn quiet" @click="comparing = true">See the differences</button>
        <button type="button" class="btn quiet" @click="tabs.reload(path)">Reload</button>
        <button type="button" class="btn quiet danger" :disabled="tab.saving" @click="tabs.overwrite(path)">Overwrite</button>
      </template>
    </div>
    <div v-if="tab.failure" class="file-editor__bar file-editor__bar--failed" role="alert">
      <AppIcon name="alert" /><p>The file was not saved. {{ tab.failure }}</p>
    </div>

    <PageView v-if="asPage" :key="pages.pathOf(page!)" :of="page!" />
    <CodeEditor
      v-else-if="tab.state === 'text'" ref="editor" class="file-editor__text" :text="tab.text" :name="name" :signs="comments.signs.value" :below="comments.below.value"
      @change="tabs.setText(path, $event)" @comment="comments.press"
    >
      <template #below="{ line }">
        <CommentCard v-for="t in comments.shownAt(line)" :key="t.id" about="" :thread="t" />
        <CommentForm
          v-if="comments.writing.value?.to === line" v-model="comments.text.value" :label="`Comment on line ${line}`" placeholder="What should be different here?" verb="Comment" undo="Cancel"
          :send="comments.write" @undo="comments.stop"
        />
      </template>
    </CodeEditor>
    <PictureView v-else-if="tab.picture" :of="tab.picture" :name="name" />
    <div v-else-if="tab.state === 'binary'" class="file-editor__none">
      <AppIcon name="file" :size="24" />
      <p>This is a binary file of {{ bytes(tab.size) }}. It has no text to show or change here.</p>
    </div>
    <div v-else-if="tab.state === 'failed'" class="file-editor__none" role="alert">
      <AppIcon name="alert" :size="24" />
      <p>The file cannot be shown. {{ tab.problem }}</p>
      <button type="button" class="btn quiet" @click="tabs.retry(path)">Try again</button>
    </div>
    <LoadingLines v-else class="file-editor__loading" :lines="8" />

    <SendComments class="file-editor__send" :of="comments.toSend.value" />

    <AppDialog :open="comparing" size="wide" :title="name" description="Green lines are only on disk, red ones only in what you wrote." @close="comparing = false">
      <DiffFileView v-if="changes" :file="changes" />
      <template #foot>
        <button type="button" class="btn ghost" @click="comparing = false">Keep editing</button>
        <button type="button" class="btn ghost" @click="tabs.reload(path)">Reload</button>
        <button type="button" class="btn ghost danger" :disabled="tab.saving" @click="tabs.overwrite(path)">Overwrite</button>
      </template>
    </AppDialog>
  </section>
</template>

<style scoped>
.file-editor {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.file-editor > header {
  flex: none;
  display: flex;
  align-items: center;
  gap: 12px;
  box-sizing: border-box;
  min-height: 38px;
  padding: 5px 12px 5px 16px;
  border-bottom: 1px solid var(--rule);
}
/* A long path loses its beginning, not the name of the file. */
.file-editor__path {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  direction: rtl;
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.file-editor__said {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.file-editor__bar {
  flex: none;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 7px 12px 7px 16px;
  border-bottom: 1px solid var(--rule);
  background: var(--tint-amber);
  font-size: var(--fs-base);
}
.file-editor__bar > svg {
  color: var(--warn);
}
.file-editor__bar--failed {
  background: var(--tint-red);
}
.file-editor__bar--failed > svg {
  color: var(--err);
}
.file-editor__bar > p {
  flex: 1 1 240px;
  margin: 0;
}
.file-editor__text {
  flex: 1;
}
.file-editor__send {
  flex: none;
  padding: 8px 16px;
  border-top: 1px solid var(--rule);
}
.file-editor__none {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  margin: 0;
  padding: 24px;
  color: var(--ink-3);
  text-align: center;
}
.file-editor__loading {
  padding: 14px 20px;
}
.file-editor__none > p {
  max-width: 46ch;
  margin: 0;
}
@media (max-width: 720px) {
  .file-editor > header:has(.file-editor__said:not(:empty)) {
    flex-wrap: wrap;
    row-gap: 0;
  }
  header:has(.file-editor__said:not(:empty)) > .file-editor__path {
    flex-basis: 100%;
  }
  .file-editor__said {
    flex: 1;
  }
}
</style>
