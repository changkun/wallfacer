// What is open around the page: the dialogs and panels that any screen can ask
// for, and the controls the page on screen puts in the top bar.
import { defineStore } from 'pinia';
import { ref, shallowRef, type Component } from 'vue';
import { getStored, setStored } from '../lib/storage';

const SHOW_ARCHIVED_KEY = 'wallfacer-show-archived';

export const useUiStore = defineStore('ui', () => {
  const showPalette = ref(false);
  // Text the search opens with.
  const paletteSeed = ref('');
  function openPaletteWith(seed: string) {
    paletteSeed.value = seed;
    showPalette.value = true;
  }

  const showShortcuts = ref(false);
  const showNewWorkspace = ref(false);
  // The workspace whose settings are open.
  const editWorkspaceId = ref<string | null>(null);
  const showSystemPrompts = ref(false);
  // True while the server changes the workspace: the page still shows the old one.
  const switchingWorkspace = ref(false);
  // Below the phone breakpoint the navigation is a drawer.
  const railOpen = ref(false);

  // The board's composer opens when this is set, and clears it.
  const newTask = ref(false);
  const showExplorer = ref(false);
  const showTrash = ref(false);
  const showArchived = ref(getStored(SHOW_ARCHIVED_KEY) === 'true');
  function setShowArchived(on: boolean) {
    showArchived.value = on;
    setStored(SHOW_ARCHIVED_KEY, String(on));
  }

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
    showShortcuts, showNewWorkspace, editWorkspaceId, showSystemPrompts,
    switchingWorkspace, railOpen,
    newTask, showExplorer, showTrash, showArchived, setShowArchived,
    topbarActions, setTopbarActions, clearTopbarActions,
    dispatchedIds, markDispatched, consumeDispatched,
  };
});
