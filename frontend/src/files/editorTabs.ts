// The files that are open, with the text the person has written in them. They live
// here and not in the editor, so that nothing is lost when another page is opened.
import { defineStore } from 'pinia';
import { computed, ref, watch } from 'vue';
import { t } from '../i18n';
import { basename, movedTo, parentOf } from '../lib/paths';
import { getStored, removeStored, setStored } from '../lib/storage';
import { useDialogStore } from '../ui/dialog';
import { pageName } from './pages';
import { hasChanged, isGone, readFile, saveFile, whyNot } from './file';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

// Browsers keep ⌘W for themselves, so a page can only bring the tabs back.
const STORAGE_KEY = 'wallfacer-editor-tabs';

export interface FileTab {
  /** The whole path, which also tells the tab from the others. */
  path: string;
  /** The folder of the workspace that the file is in, or that of its artifacts. */
  workspace: string;
  /** Opened with one click: the next file opened so takes its place. */
  preview: boolean;
  /** 'waiting' until the tab is first looked at. */
  state: 'waiting' | 'loading' | 'text' | 'binary' | 'failed';
  problem: string;
  size: number;
  /** Of a file that is one. */
  picture: Blob | null;
  /** What the editor shows, and what of it is on disk under which version. */
  text: string;
  saved: string;
  version: string;
  /** What is on disk now, when it is neither what was read nor what was saved. */
  disk: { text: string; version: string; gone: boolean } | null;
  saving: boolean;
  /** Why the last save failed. */
  failure: string;
  savedAt: number;
}

function newTab(path: string, workspace: string, preview: boolean): FileTab {
  return {
    path, workspace, preview, state: 'waiting', problem: '', size: 0, picture: null,
    text: '', saved: '', version: '', disk: null, saving: false, failure: '', savedAt: 0,
  };
}

const edited = (tab: FileTab) => tab.text !== tab.saved;

export const useEditorTabsStore = defineStore('editorTabs', () => {
  const workspace = useOpenWorkspaceStore();
  const dialog = useDialogStore();

  // A file of another workspace stays open, with its text, until that
  // workspace is opened again: the server gives and takes files of the open one.
  const all = ref<FileTab[]>([]);
  const here = computed(() => all.value.filter((t) => workspace.openable.includes(t.workspace)));
  const isArtifact = (tab: Pick<FileTab, 'workspace'>) => tab.workspace === workspace.pagesFolder;
  const tabs = computed(() => here.value.filter((t) => !isArtifact(t)));
  /** The open ones have no tabs, but what was written in the source of one stays as well. */
  const artifacts = computed(() => here.value.filter(isArtifact));
  const chosen = ref('');
  const find = (path: string) => here.value.find((t) => t.path === path);
  /** The path of the file on top, or '' while the page shows none. */
  const activeId = computed<string>({
    get: () => find(chosen.value)?.path ?? '',
    set: (id) => { chosen.value = id; },
  });
  /** The file that is to have the focus when its text is there, and on which line. */
  const wanted = ref<{ path: string; line?: number } | null>(null);

  /** The folders in which the server makes a commit of each save. */
  const repositories = ref<string[]>([]);
  watch(() => tabs.value.length > 0 && workspace.foldersKey, async (needed) => {
    if (!needed) return;
    try {
      const folders = await call('GET /git/status');
      repositories.value = folders.filter((f) => f.is_git_repo).map((f) => f.path);
    } catch { /* Then the editor says nothing about commits. */ }
  });

  const isDirty = (path: string) => { const t = find(path); return !!t && edited(t); };

  /** The name of the artifact, or of the file, after its folder when another open one has the same. */
  function labelFor(tab: FileTab): string {
    if (isArtifact(tab)) return pageName(tab.path.slice(tab.workspace.length + 1));
    const name = basename(tab.path);
    const alone = tabs.value.every((t) => t === tab || basename(t.path) !== name);
    return alone ? name : `${basename(parentOf(tab.path))}/${name}`;
  }

  /** Opens a file, or shows it when it is open. With keep it stays open when the next one is looked at. */
  function openFile(workspace: string, path: string, options: { keep?: boolean; focus?: boolean; line?: number } = {}) {
    const there = find(path);
    if (there) {
      if (options.keep) there.preview = false;
    } else {
      const tab = newTab(path, workspace, !options.keep);
      const slot = all.value.findIndex((t) => t.preview && here.value.includes(t) && isArtifact(t) === isArtifact(tab));
      if (slot >= 0 && !options.keep) all.value.splice(slot, 1, tab);
      else all.value.push(tab);
    }
    chosen.value = path;
    if (options.focus || options.line) wanted.value = { path, line: options.line };
  }

  watch(() => find(activeId.value), (tab) => { if (tab?.state === 'waiting') void look(tab); });

  const looks = new Map<string, number>();
  /** Reads a file, for the first time or because it may have changed. */
  async function look(tab: FileTab) {
    const turn = (looks.get(tab.path) ?? 0) + 1;
    looks.set(tab.path, turn);
    // An answer from before a save, or before a later look, is out of date.
    const { version } = tab;
    const late = () => looks.get(tab.path) !== turn || tab.saving || tab.version !== version || !all.value.includes(tab);
    const first = tab.state !== 'text';
    if (first) tab.state = 'loading';
    try {
      const now = await readFile({ workspace: tab.workspace, path: tab.path });
      if (late()) return;
      if (now.kind === 'binary') {
        if (first || !edited(tab)) Object.assign(tab, { state: 'binary', size: now.size, picture: now.picture });
      } else if (first || !edited(tab) || now.text === tab.text) {
        Object.assign(tab, { state: 'text', text: now.text, saved: now.text, version: now.version, disk: null });
      } else {
        tab.disk = now.version === tab.version ? null : { text: now.text, version: now.version, gone: false };
      }
    } catch (e) {
      if (late()) return;
      if (first) Object.assign(tab, { state: 'failed', problem: whyNot(e) });
      else if (isGone(e)) tab.disk = { text: '', version: '', gone: true };
      // Otherwise the text that was read stays; the save will tell.
    }
  }

  /** Reads the open files again that are in one of these folders. */
  function lookAgain(folders: string[] | null) {
    for (const tab of here.value) {
      if (tab.state === 'waiting' || tab.state === 'loading' || tab.saving) continue;
      if (!folders || folders.includes(parentOf(tab.path))) void look(tab);
    }
  }

  function setText(path: string, text: string) {
    const tab = find(path);
    if (!tab) return;
    tab.text = text;
    if (edited(tab)) tab.preview = false;
  }

  /** Saves what was written. When the file has changed meanwhile, it is left alone and the tab says so. */
  async function save(path: string) {
    const tab = find(path);
    if (!tab || tab.state !== 'text' || tab.saving) return;
    tab.preview = false;
    if (!edited(tab) || tab.disk) return;
    await write(tab, tab.version);
  }

  /** Saves over what is on disk now. */
  async function overwrite(path: string) {
    const tab = find(path);
    // It names what the person was told about; a still newer change is told too.
    if (tab?.disk && !tab.saving) await write(tab, tab.disk.version);
  }

  async function write(tab: FileTab, startedFrom: string) {
    const { text } = tab;
    tab.saving = true;
    tab.failure = '';
    let changed = false;
    try {
      const version = await saveFile(tab.workspace, tab.path, text, startedFrom);
      // The person may have gone on writing.
      Object.assign(tab, { saved: text, version, disk: null, savedAt: Date.now() });
    } catch (e) {
      changed = hasChanged(e);
      if (!changed) tab.failure = whyNot(e);
    } finally {
      tab.saving = false;
    }
    if (changed) await look(tab);
  }

  const discard = (tab: FileTab) => dialog.discard(t('Your changes to {0} are not saved.', basename(tab.path)));

  /** Takes what is on disk instead of what was written, which the person has seen beside each other. */
  function reload(path: string) {
    const tab = find(path);
    if (!tab?.disk) return;
    Object.assign(tab, { text: tab.disk.text, saved: tab.disk.text, version: tab.disk.version, disk: null, failure: '' });
  }

  /** Takes back what was written, once the person knows that it is lost. */
  async function revert(path: string) {
    const tab = find(path);
    if (tab && edited(tab) && await discard(tab)) Object.assign(tab, { text: tab.saved, failure: '' });
  }

  async function retry(path: string) {
    const tab = find(path);
    if (tab?.state === 'failed') await look(tab);
  }

  async function close(path: string) {
    const tab = find(path);
    if (tab && (!edited(tab) || await discard(tab))) drop(path);
  }

  /** Closes a file, with what was written in it, and shows its neighbor. An artifact has none. */
  function drop(path: string) {
    const tab = find(path);
    if (!tab) return;
    const at = tabs.value.indexOf(tab);
    const next = at < 0 ? undefined : tabs.value[at + 1] ?? tabs.value[at - 1];
    if (activeId.value === path) chosen.value = next?.path ?? '';
    all.value.splice(all.value.indexOf(tab), 1);
  }

  const filesIn = (path: string) => here.value.filter((t) => movedTo(t.path, path, '') !== null);
  /** Whether something that is not saved was written in a file, or in one of a folder. */
  const isEditedIn = (path: string) => filesIn(path).some(edited);
  /** Closes a file that was deleted, or those of a folder. */
  const forget = (path: string) => { for (const tab of filesIn(path)) drop(tab.path); };

  /** Keeps what is open, and what was written in it, when a file or a folder gets another name. */
  function move(from: string, to: string) {
    const top = activeId.value;
    for (const tab of filesIn(from)) {
      tab.path = movedTo(tab.path, from, to)!;
      if (tab.state === 'loading') void look(tab); // the answer would be for the name before
    }
    chosen.value = movedTo(top, from, to) ?? top;
  }

  let restored = false;
  /** Opens the files again that were open when the page was left. */
  function restore() {
    if (restored) return;
    restored = true;
    let kept: { tabs?: Pick<FileTab, 'path' | 'workspace' | 'preview'>[] };
    try { kept = JSON.parse(getStored(STORAGE_KEY) ?? '{}'); } catch { return; }
    for (const t of kept.tabs ?? []) {
      if (all.value.every((open) => open.path !== t.path)) all.value.push(newTab(t.path, t.workspace, !!t.preview));
    }
  }
  watch(() => JSON.stringify({ tabs: all.value.map(({ path, workspace, preview }) => ({ path, workspace, preview })) }), (now) => {
    if (all.value.length) setStored(STORAGE_KEY, now);
    else removeStored(STORAGE_KEY);
  });

  // On every page, for the text is kept on every page.
  if (typeof window !== 'undefined') {
    window.addEventListener('beforeunload', (e) => {
      if (!all.value.some(edited)) return;
      e.preventDefault();
      e.returnValue = true; // Some browsers ask only for this one.
    });
  }

  return {
    tabs, artifacts, activeId, wanted, repositories, find, isDirty, labelFor,
    openFile, lookAgain, setText, save, overwrite, reload, revert, retry, close, drop, isEditedIn, forget, move, restore,
  };
});
