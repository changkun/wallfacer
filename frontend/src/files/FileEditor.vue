<script setup lang="ts">
// One open file: whether it is saved and its tools, which are in the bar while it is on top,
// and its text, or what a browser makes of it. When the file was changed by someone else meanwhile, it says
// so and waits for the person to choose. Alone it has its name in the bar as well, with what
// else a list or a tab has for it. A narrow page has nothing beside its lines.
import { computed, nextTick, ref, watch } from 'vue';
import AskField from '../chat/AskField.vue';
import CommentCard from '../comments/CommentCard.vue';
import CommentForm from '../comments/CommentForm.vue';
import SendComments from '../comments/SendComments.vue';
import { t } from '../i18n';
import { bytes, time } from '../lib/format';
import { taskLink } from '../lib/links';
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
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import CodeEditor from './CodeEditor.vue';
import { compare } from './compare';
import { useEditorTabsStore } from './editorTabs';
import { CHANGE, useEntries } from './entries';
import EntryName from './EntryName.vue';
import { entryAt, useFileTreeStore } from './fileTree';
import { useCommentsHere } from './commentsHere';
import { useHistoryHere } from './historyHere';
import MarkdownFile from './MarkdownFile.vue';
import { isMarkdown } from './markdownPage';
import PageMenu from './PageMenu.vue';
import { usePageOf } from './pageOf';
import { isWebPage, usePagesStore } from './pages';
import PageView from './PageView.vue';
import PictureView from './PictureView.vue';
import { useTouchedStore } from './touched';

const props = defineProps<{ path: string; /** It is the one that is seen. */ onTop: boolean; /** No list and no tabs are beside it. */ alone: boolean; /** Nothing has room beside its lines. */ narrow: boolean }>();
const tabs = useEditorTabsStore();
const tree = useFileTreeStore();
const workspace = useOpenWorkspaceStore();

const tab = computed(() => tabs.find(props.path));
const edited = computed(() => tabs.isDirty(props.path));
const name = computed(() => basename(props.path));

const said = computed(() => {
  const now = tab.value;
  if (now?.state !== 'text') return '';
  if (now.saving) return t('Saving…');
  if (edited.value) return tabs.repositories.includes(now.workspace) ? t('Not saved. Saving also commits.') : t('Not saved');
  return now.savedAt ? t('Saved {0}', time(now.savedAt)) : '';
});

const pages = usePagesStore();
const { page, coming } = usePageOf(() => tab.value);
const isKept = computed(() => !!tab.value && tab.value.workspace === workspace.pagesFolder);
/** A picture that is text, with the changes that are not saved yet. */
const drawn = computed(() => (!page.value && tab.value?.state === 'text' && /\.svg$/i.test(props.path) ? new Blob([tab.value.text], { type: 'image/svg+xml' }) : null));
/** What is not saved yet was written in the source. */
const look = ref<'page' | 'source'>(edited.value ? 'source' : 'page');
const LOOKS = computed(() => [{ value: 'page', label: isMarkdown(props.path) || (isKept.value && isWebPage(props.path)) ? t('Preview') : isWebPage(props.path) ? t('Page') : t('Picture') }, { value: 'source', label: t('Source') }] as const);
const hasLooks = computed(() => tab.value?.state === 'text' && (!!page.value || !!coming.value || !!drawn.value || isMarkdown(props.path)));
// A page can be too long for the editor, and a picture has no text.
const asPage = computed(() => page.value && (look.value === 'page' || ['failed', 'binary'].includes(tab.value?.state ?? '')));
/** Whether its text is seen as what it stands for. */
const asRead = computed(() => hasLooks.value && look.value === 'page');
watch(() => tab.value?.state, () => { if (isMarkdown(props.path) && tab.value?.state === 'text' && !tab.value.text) look.value = 'source'; }, { immediate: true });
// A line is only in the source.
watch(() => tabs.wanted, (wanted) => { if (wanted?.path === props.path) look.value = wanted.line ? 'source' : look.value; }, { immediate: true });
watch(() => tab.value?.savedAt, () => { if (isKept.value) void pages.list.reload(); });

const touched = useTouchedStore();
watch(() => tab.value?.disk?.version, (version) => { if (version) void touched.list.reload(); });
/** Whose change is on disk, when it is known. */
const changedBy = computed(() => touched.taskOf(props.path));
const comparing = ref(false);
const changes = computed(() => (comparing.value && tab.value?.disk ? compare(tree.placeOf(tab.value.workspace, props.path), tab.value.text, tab.value.disk.text) : null));
watch(() => tab.value?.disk, (disk) => { if (!disk) comparing.value = false; });

// The server takes comments on the files of repositories.
const comments = useCommentsHere(tab, () => !edited.value && !tab.value?.disk && !isKept.value, () => props.narrow);

const editor = ref<InstanceType<typeof CodeEditor> | null>(null);
const writing = ref(false);
watch(() => (tabs.wanted?.path === props.path && editor.value ? tabs.wanted : null), async (wanted) => {
  if (!wanted) return;
  tabs.wanted = null;
  await nextTick();
  editor.value?.focus(wanted.line);
  if (wanted.line) comments.open(wanted.line);
}, { immediate: true, flush: 'post' });

// --- What is in the menu of the bar ---

const entries = useEntries();
const entry = computed(() => entryAt(tab.value!.workspace, props.path, false, isKept.value ? tabs.labelFor(tab.value!) : undefined));
const title = ref<InstanceType<typeof EntryName> | null>(null);
/** Where the bar has no room for the choice beside the menu, it is in it. */
const looks = computed<MenuItem[]>(() => (barIsTight.value && hasLooks.value ? LOOKS.value.map(({ value, label }) => ({ id: value, label, checked: look.value === value })) : []));
const inSource = computed(() => tab.value?.state === 'text' && !asPage.value && !asRead.value);
const history = useHistoryHere(tab, () => props.onTop && inSource.value && !props.narrow && !isKept.value);
const onLines = computed<MenuItem[]>(() => (props.narrow && inSource.value && comments.signs.value ? [
  { id: 'comment', label: t('Comment'), icon: 'chat', separated: true },
  ...(comments.hasDone.value ? [{ id: 'done', label: t('Resolved comments'), checked: comments.showDone.value }] : []),
] : []));
const first = computed(() => [...looks.value, ...onLines.value]);
/** What a list or a tab has for a file. An artifact has neither, and deletes itself from its own menu. */
const last = computed<readonly MenuItem[]>(() => {
  if (isKept.value) return edited.value ? [{ id: 'revert', label: t('Discard changes'), icon: 'restore', separated: true }] : [];
  return props.alone ? CHANGE : [];
});
function pick(id: string) {
  if (id === 'page' || id === 'source') look.value = id;
  else if (id === 'comment') comments.begin(editor.value!.linesHere());
  else if (id === 'done') comments.showDone.value = !comments.showDone.value;
  else if (id === 'revert') void tabs.revert(props.path);
  else if (id === 'rename') title.value?.rename();
  else if (id === 'delete') void entries.remove(entry.value);
}
</script>

<template>
  <section v-if="tab" class="file-editor" :aria-label="name">
    <EntryName v-if="onTop && alone" ref="title" :of="entry" />
    <InBar v-if="onTop" place="tools">
      <span class="file-editor__said" :class="barIsTight ? 'file-editor__said--heard' : 'topbar__yields'" role="status" :title="said">{{ said }}</span>
      <!-- It comes and goes, so it stands before what stays. -->
      <button
        v-if="edited && !tab.disk" type="button" class="btn ghost" :disabled="tab.saving"
        :title="t('Save ({0})', hint('save'))" @click="tabs.save(path)"
      >Save</button>
      <AppSegments v-if="hasLooks && !barIsTight" v-model="look" label="View" :options="LOOKS" />
      <PageMenu v-if="page" :of="page" :first="first" :last="last" @select="pick" />
      <BarMenu v-else-if="first.length || last.length" :items="[...first, ...last]" :label="t('More for “{0}”', name)" @select="pick" />
    </InBar>

    <div v-if="tab.disk" class="file-editor__bar file-editor__bar--line" role="alert">
      <AppIcon name="warning" />
      <template v-if="tab.disk.gone">
        <p>This file was deleted on disk.</p>
        <button type="button" class="btn quiet" @click="tabs.close(path)">Close</button>
        <button type="button" class="btn sm" :disabled="tab.saving" @click="tabs.overwrite(path)">Restore</button>
      </template>
      <template v-else>
        <p v-if="changedBy" :title="changedBy.title">Changed by <RouterLink :to="taskLink(changedBy.id)">{{ changedBy.title }}</RouterLink></p>
        <p v-else>This file was changed on disk.</p>
        <button type="button" class="btn sm" @click="comparing = true">Compare</button>
      </template>
    </div>
    <div v-if="tab.failure" class="file-editor__bar file-editor__bar--failed" role="alert">
      <p><AppIcon name="alert" /> The file was not saved. {{ tab.failure }}</p>
    </div>

    <PageView v-if="asPage" :key="pages.pathOf(page!)" :of="page!" />
    <div v-else-if="asRead && coming" class="file-editor__coming"><LoadState :of="coming" failed="The page could not be loaded." :lines="8" /></div>
    <PictureView v-else-if="asRead && drawn" :of="drawn" :name="name" />
    <MarkdownFile v-else-if="asRead" :text="tab.text" :folder="tab.workspace" :path="path" @open="tabs.openFile(tab.workspace, $event)" />
    <CodeEditor
      v-else-if="tab.state === 'text'" ref="editor" class="file-editor__text" :text="tab.text" :name="name" :signs="comments.signs.value" :below="comments.below.value" :history="history" :plain="narrow"
      @change="tabs.setText(path, $event)" @comment="comments.press" @focusin="writing = true" @focusout="writing = false"
    >
      <template #below="{ line }">
        <CommentCard v-for="t in comments.shownAt(line)" :key="t.id" about="" :thread="t" />
        <CommentForm
          v-if="onTop && comments.writing.value?.to === line" v-model="comments.text.value" :label="t('Comment on line {0}', line)" placeholder="Add a comment" verb="Comment" undo="Cancel"
          agent :send="comments.write" @undo="comments.stop"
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

    <!-- The keyboard leaves no room for a second field. -->
    <AskField v-if="narrow && onTop && !writing" :label="isKept ? t('Ask about this artifact') : page ? t('Ask about this page') : t('Ask about this file')" />
    <AtFoot v-if="onTop && !isKept && comments.toSend.value.length" v-slot="{ there }" as="step"><SendComments :class="{ 'file-editor__send': !there }" :of="comments.toSend.value" /></AtFoot>

    <AppDialog :open="comparing" size="wide" :title="name" description="Green: on disk. Red: your version." @close="comparing = false">
      <DiffFileView v-if="changes" :file="changes" />
      <template #foot>
        <button type="button" class="btn ghost" @click="comparing = false">Cancel</button>
        <button type="button" class="btn ghost danger" title="Discards your version" @click="tabs.reload(path)">Reload</button>
        <button type="button" class="btn ghost danger" title="Replaces the version on disk" :disabled="tab.saving" @click="tabs.overwrite(path)">Overwrite</button>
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
.file-editor__bar--failed svg {
  color: var(--err);
}
.file-editor__bar > p {
  flex: 1 1 240px;
  margin: 0;
}
.file-editor__bar--line {
  flex-wrap: nowrap;
}
.file-editor__bar--line > p {
  flex: 1 1 0;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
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
