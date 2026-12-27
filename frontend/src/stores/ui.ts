// What is open around the page: the dialogs and panels that any screen can ask
// for, and the controls the page on screen puts in the top bar.
import { defineStore } from 'pinia';
import { ref, shallowRef, type Component } from 'vue';
import type { TeamBoardHere } from '../api/types';
import type { LookFile, RuleExcuse } from '../api/types.gen';

export const useUiStore = defineStore('ui', () => {
  const showPalette = ref(false);
  // Text the search opens with.
  const paletteSeed = ref('');
  function openPaletteWith(seed: string) {
    paletteSeed.value = seed;
    showPalette.value = true;
  }

  const showShortcuts = ref(false);
  // The menu of workspaces. With folderWanted it goes on to choosing a folder.
  const showWorkspaces = ref(false);
  const folderWanted = ref(false);
  function openFolder() {
    folderWanted.value = true;
    showWorkspaces.value = true;
  }
  // The workspace whose settings are open.
  const editWorkspaceId = ref<string | null>(null);
  const showSystemPrompts = ref(false);
  // True while the server changes the workspace: the page still shows the old one.
  const switchingWorkspace = ref(false);
  // Below the phone breakpoint the navigation is a drawer.
  const railOpen = ref(false);

  // The dialog that writes a new task is open.
  const newTask = ref(false);
  const showExplorer = ref(false);
  const showTrash = ref(false);
  // The task whose settings are being changed.
  const editTaskId = ref<string | null>(null);
  // The task that has stopped at a limit, which is being raised.
  const limitsTaskId = ref<string | null>(null);
  // The task whose work the person accepts, the changes to look at before, and what they have
  // said about it so far.
  const lookFirst = shallowRef<{ task: string; files: LookFile[]; body: { message?: string; anyway?: RuleExcuse[] } } | null>(null);
  // The task that the person leaves to somebody else.
  const handOverTaskId = ref<string | null>(null);
  // The board of the team for which a folder is asked.
  const openBoard = shallowRef<TeamBoardHere | null>(null);

  // The page registers its controls when it mounts and clears them when it
  // goes. Shallow, so that Vue does not make the component itself reactive.
  const topbarActions = shallowRef<Component | null>(null);
  function setTopbarActions(c: Component | null) { topbarActions.value = c; }
  function clearTopbarActions(c?: Component) {
    if (!c || topbarActions.value === c) topbarActions.value = null;
  }

  // Tasks that have just been dispatched from a spec; the card of each shows
  // that once, also when the person comes to the board later.
  const dispatchedIds = ref<Set<string>>(new Set());
  function markDispatched(ids: string[]) {
    dispatchedIds.value = new Set([...dispatchedIds.value, ...ids]);
  }
  function consumeDispatched(id: string) {
    const next = new Set(dispatchedIds.value);
    if (next.delete(id)) dispatchedIds.value = next;
  }

  return {
    showPalette, paletteSeed, openPaletteWith,
    showShortcuts, showWorkspaces, folderWanted, openFolder, editWorkspaceId, showSystemPrompts,
    switchingWorkspace, railOpen,
    newTask, editTaskId, limitsTaskId, lookFirst, handOverTaskId, openBoard, showExplorer, showTrash,
    topbarActions, setTopbarActions, clearTopbarActions,
    dispatchedIds, markDispatched, consumeDispatched,
  };
});
