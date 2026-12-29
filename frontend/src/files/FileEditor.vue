<script setup lang="ts">
// One open file: whether it is saved and its tools, which are in the bar while it is on top,
// and its text, or what a browser makes of it. When the file was changed by someone else meanwhile, it says
// so and waits for the person to choose.
import { computed, nextTick, ref, watch } from 'vue';
import CommentCard from '../comments/CommentCard.vue';
import CommentForm from '../comments/CommentForm.vue';
import SendComments from '../comments/SendComments.vue';
import { bytes, time } from '../lib/format';
import { basename } from '../lib/paths';
import AppDialog from '../ui/AppDialog.vue';
import AppIcon from '../ui/AppIcon.vue';
import type { MenuItem } from '../ui/AppMenu.vue';
import AppSegments from '../ui/AppSegments.vue';
import AtFoot from '../ui/AtFoot.vue';
import { barIsTight } from '../ui/bar';
import BarMenu from '../ui/BarMenu.vue';
import InBar from '../ui/InBar.vue';
import LoadingLines from '../ui/LoadingLines.vue';
import LoadState from '../ui/LoadState.vue';
import { hint } from '../ui/shortcuts';
import DiffFileView from '../task/open/DiffFileView.vue';
import CodeEditor from './CodeEditor.vue';
import { compare } from './compare';
import { useEditorTabsStore } from './editorTabs';
import { useFileTreeStore } from './fileTree';
import { useCommentsHere } from './commentsHere';
import MarkdownFile from './MarkdownFile.vue';
import PageMenu from './PageMenu.vue';
import { usePageOf } from './pageOf';
import { isWebPage, usePagesStore } from './pages';
import PageView from './PageView.vue';
import PictureView from './PictureView.vue';

const props = defineProps<{ path: string; /** It is the one that is seen. */ onTop: boolean }>();
const tabs = useEditorTabsStore();
const tree = useFileTreeStore();

const tab = computed(() => tabs.find(props.path));
const edited = computed(() => tabs.isDirty(props.path));
const name = computed(() => basename(props.path));

const said = computed(() => {
  const t = tab.value;
  if (t?.state !== 'text') return '';
  if (t.saving) return 'Saving…';
  if (edited.value) return tabs.repositories.includes(t.workspace) ? 'Not saved. Saving also commits.' : 'Not saved';
  return t.savedAt ? `Saved ${time(t.savedAt)}` : '';
});

const pages = usePagesStore();
const { page, coming } = usePageOf(() => tab.value);
const isKept = computed(() => !!page.value && pages.isKept(page.value));
const isMarkdown = computed(() => /\.(md|markdown)$/i.test(props.path));
/** A picture that is text, with the changes that are not saved yet. */
const drawn = computed(() => (!page.value && tab.value?.state === 'text' && /\.svg$/i.test(props.path) ? new Blob([tab.value.text], { type: 'image/svg+xml' }) : null));
/** What is not saved yet was written in the source. */
const look = ref<'page' | 'source'>(edited.value ? 'source' : 'page');
const LOOKS = computed(() => [{ value: 'page', label: isMarkdown.value ? 'Preview' : isWebPage(props.path) ? 'Page' : 'Picture' }, { value: 'source', label: 'Source' }] as const);
const hasLooks = computed(() => tab.value?.state === 'text' && (!!page.value || !!coming.value || !!drawn.value || isMarkdown.value));
/** Where the bar has no room for the choice beside the menu, it is in it. */
const looks = computed<MenuItem[]>(() => (barIsTight.value && hasLooks.value ? LOOKS.value.map(({ value, label }) => ({ id: value, label, checked: look.value === value })) : []));
const show = (id: string) => { look.value = id === 'page' ? 'page' : 'source'; };
// A page can be too long for the editor, and a picture has no text.
const asPage = computed(() => page.value && (look.value === 'page' || ['failed', 'binary'].includes(tab.value?.state ?? '')));
/** Whether its text is seen as what it stands for. */
const asRead = computed(() => hasLooks.value && look.value === 'page');
watch(() => tab.value?.state, () => { if (isMarkdown.value && tab.value?.state === 'text' && !tab.value.text) look.value = 'source'; }, { immediate: true });
// A line is only in the source.
watch(() => tabs.wanted, (wanted) => { if (wanted?.path === props.path) look.value = wanted.line ? 'source' : look.value; }, { immediate: true });
watch(() => tab.value?.savedAt, () => { if (isKept.value) void pages.list.reload(); });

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
    <InBar v-if="onTop" place="tools">
      <span class="file-editor__said" :class="barIsTight ? 'file-editor__said--heard' : 'topbar__yields'" role="status" :title="said">{{ said }}</span>
      <!-- It comes and goes, so it stands before what stays. -->
      <button
        v-if="tab.state === 'text' && (!asRead || edited)" type="button" class="btn ghost" :disabled="!edited || tab.saving || !!tab.disk"
        :title="`Save (${hint('save')})`" @click="tabs.save(path)"
      >Save</button>
      <AppSegments v-if="hasLooks && !barIsTight" v-model="look" label="View" :options="LOOKS" />
      <PageMenu v-if="page" :of="page" :first="looks" @select="show" />
      <BarMenu v-else-if="looks.length" :items="looks" :label="`More for “${name}”`" @select="show" />
    </InBar>

    <div v-if="tab.disk" class="file-editor__bar" role="alert">
      <AppIcon name="warning" />
      <p v-if="tab.disk.gone">This file was deleted on disk.</p>
      <p v-else>This file was changed on disk. Your changes are not saved.</p>
      <template v-if="tab.disk.gone">
        <button type="button" class="btn quiet" @click="tabs.close(path)">Close</button>
        <button type="button" class="btn sm" :disabled="tab.saving" @click="tabs.overwrite(path)">Restore</button>
      </template>
      <template v-else>
        <button type="button" class="btn quiet" @click="comparing = true">Compare</button>
        <button type="button" class="btn quiet" @click="tabs.reload(path)">Reload</button>
        <button type="button" class="btn quiet danger" :disabled="tab.saving" @click="tabs.overwrite(path)">Overwrite</button>
      </template>
    </div>
    <div v-if="tab.failure" class="file-editor__bar file-editor__bar--failed" role="alert">
      <AppIcon name="alert" /><p>The file was not saved. {{ tab.failure }}</p>
    </div>

    <PageView v-if="asPage" :key="pages.pathOf(page!)" :of="page!" />
    <div v-else-if="asRead && coming" class="file-editor__coming"><LoadState :of="coming" failed="The page could not be loaded." :lines="8" /></div>
    <PictureView v-else-if="asRead && drawn" :of="drawn" :name="name" />
    <MarkdownFile v-else-if="asRead" :text="tab.text" :folder="tab.workspace" :path="path" @open="tabs.openFile(tab.workspace, $event)" />
    <CodeEditor
      v-else-if="tab.state === 'text'" ref="editor" class="file-editor__text" :text="tab.text" :name="name" :signs="comments.signs.value" :below="comments.below.value"
      @change="tabs.setText(path, $event)" @comment="comments.press"
    >
      <template #below="{ line }">
        <CommentCard v-for="t in comments.shownAt(line)" :key="t.id" about="" :thread="t" />
        <CommentForm
          v-if="onTop && comments.writing.value?.to === line" v-model="comments.text.value" :label="`Comment on line ${line}`" placeholder="Add a comment" verb="Comment" undo="Cancel"
          :send="comments.write" @undo="comments.stop"
        />
      </template>
    </CodeEditor>
    <PictureView v-else-if="tab.picture" :of="tab.picture" :name="name" />
    <div v-else-if="tab.state === 'binary'" class="file-editor__none">
      <AppIcon name="file" :size="24" />
      <p>Binary file, {{ bytes(tab.size) }}</p>
    </div>
    <div v-else-if="tab.state === 'failed'" class="file-editor__none" role="alert">
      <AppIcon name="alert" :size="24" />
      <p>The file could not be opened. {{ tab.problem }}</p>
      <button type="button" class="btn quiet" @click="tabs.retry(path)">Retry</button>
    </div>
    <LoadingLines v-else class="file-editor__loading" :lines="8" />

    <AtFoot v-if="onTop && comments.toSend.value.length" v-slot="{ there }" as="step"><SendComments :class="{ 'file-editor__send': !there }" :of="comments.toSend.value" /></AtFoot>

    <AppDialog :open="comparing" size="wide" :title="name" description="Green: on disk. Red: your version." @close="comparing = false">
      <DiffFileView v-if="changes" :file="changes" />
      <template #foot>
        <button type="button" class="btn ghost" @click="comparing = false">Cancel</button>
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
.file-editor__said {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* The dot on the tab shows it, and a screen reader says it. */
.file-editor__said--heard {
  position: absolute;
  width: 1px;
  height: 1px;
  clip-path: inset(50%);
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
.file-editor__loading,
.file-editor__coming {
  padding: 14px 20px;
}
.file-editor__none > p {
  max-width: 46ch;
  margin: 0;
}
</style>
