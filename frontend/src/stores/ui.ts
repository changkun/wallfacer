// What is open around the page: the dialogs and panels that any screen can ask for.
import { defineStore } from 'pinia';
import { ref, shallowRef } from 'vue';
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
  // The switch in them that the person asked for, by its name.
  const editWorkspaceSwitch = ref('');
  // The repository whose hooks the person wants to read in them.
  const hooksToRead = ref('');
  function openHooks(workspace: string, folder: string) {
    hooksToRead.value = folder;
    editWorkspaceId.value = workspace;
  }
  // The folder of a new workspace, while it is asked to whom that belongs.
  const folderToGive = ref('');
  const showSystemPrompts = ref(false);
  // True while the server changes the workspace: the page still shows the old one.
  const switchingWorkspace = ref(false);
  // Below the phone breakpoint the navigation is a drawer.
  const railOpen = ref(false);

  // The dialog that writes a new task is open.
  const newTask = ref(false);
  const showTrash = ref(false);
  // The task whose settings are being changed.
  const editTaskId = ref<string | null>(null);
  // The task whose work the person accepts, the changes to look at before, and what they have
  // said about it so far.
  const lookFirst = shallowRef<{ task: string; files: LookFile[]; body: { message?: string; pull_request?: boolean; commit_changes?: boolean; anyway?: RuleExcuse[] } } | null>(null);
  // The task that the person leaves to somebody else.
  const handOverTaskId = ref<string | null>(null);
  // The board of the team for which a folder is asked.
  const openBoard = shallowRef<TeamBoardHere | null>(null);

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
    showShortcuts, showWorkspaces, folderWanted, openFolder, folderToGive, editWorkspaceId, editWorkspaceSwitch, hooksToRead, openHooks, showSystemPrompts,
    switchingWorkspace, railOpen,
    newTask, editTaskId, lookFirst, handOverTaskId, openBoard, showTrash,
    dispatchedIds, markDispatched, consumeDispatched,
  };
});
