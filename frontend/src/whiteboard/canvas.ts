// The Excalidraw canvas. It is a React component, so a React root is put into
// one element of the page. React and Excalidraw are large and need a browser:
// they are loaded when a whiteboard is opened, and not with the console.
import type { ExcalidrawElement, OrderedExcalidrawElement } from '@excalidraw/excalidraw/element/types';
import type { RemoteExcalidrawElement } from '@excalidraw/excalidraw/data/reconcile';
import type { AppState, BinaryFileData, BinaryFiles, ExcalidrawImperativeAPI, ExcalidrawProps, LibraryItems } from '@excalidraw/excalidraw/types';
import { ref, type Ref } from 'vue';
import { getStored, onStoredElsewhere, setStored } from '../lib/storage';
import type { Draft } from './drafts';
import { withoutDeleted, type Shape, type Versions } from './merge';

/** A drawing as Excalidraw writes it into a file. */
export interface Scene {
  elements: ExcalidrawElement[];
  appState?: Partial<AppState>;
  files?: BinaryFiles;
}

export interface Canvas {
  /** The shapes, those that were deleted since the start included. */
  shapes: () => readonly Shape[];
  /** The settings of the canvas that are saved with it, such as its color. */
  settings: () => string;
  /** The drawing as it is saved. */
  text: () => string;
  /** Adds what another window has saved; common is what both started from. */
  add: (theirs: Scene, common: Versions, takeSettings: boolean) => void;
  /** How many shapes are on the canvas, and how many of them are selected. */
  counts: Readonly<Ref<{ all: number; selected: number }>>;
  close: () => void;
}

// It belongs to the person and not to a workspace.
const LIBRARY_KEY = 'wallfacer-whiteboard-library';

function library(): LibraryItems | undefined {
  try { return JSON.parse(getStored(LIBRARY_KEY) ?? '') as LibraryItems; } catch { return undefined; }
}

const theme = () => (document.documentElement.dataset.theme === 'dark' ? 'dark' as const : 'light' as const);

export async function openCanvas(host: HTMLElement, saved: Scene | null, drafts: Draft[], changed: () => void): Promise<Canvas> {
  // The build puts the fonts of Excalidraw into /fonts/.
  window.EXCALIDRAW_ASSET_PATH = '/';
  const [{ createElement }, { createRoot }, excalidraw] = await Promise.all([
    import('react'), import('react-dom/client'), import('@excalidraw/excalidraw'), import('@excalidraw/excalidraw/index.css'),
  ]);
  const { CaptureUpdateAction, Excalidraw, MainMenu, WelcomeScreen, reconcileElements, restoreElements, serializeAsJSON } = excalidraw;

  function together(common: Versions, mine: readonly ExcalidrawElement[], theirs: readonly ExcalidrawElement[], state: AppState) {
    const left = withoutDeleted(common, mine, theirs);
    return reconcileElements(left.mine as OrderedExcalidrawElement[], left.theirs as RemoteExcalidrawElement[], state);
  }

  let start: Scene = saved ?? { elements: [] };
  for (const { drawing, common } of drafts) {
    const draft = JSON.parse(drawing) as Scene;
    start = {
      elements: together(common, restoreElements(draft.elements, null), restoreElements(start.elements, null), {} as AppState) as ExcalidrawElement[],
      appState: draft.appState, files: { ...start.files, ...draft.files },
    };
  }

  // React's types for JSX do not fit the menu's parts when they are made by hand.
  const h = createElement as unknown as (type: unknown, props?: unknown, ...children: unknown[]) => never;
  const { DefaultItems: item, Separator } = MainMenu;
  // Without the links to Excalidraw's own services, and without files: a drawing
  // is saved by itself, and its own menu opens and saves files.
  const menu = h(MainMenu, null,
    h(item.SearchMenu), h(item.CommandPalette), h(Separator), h(item.SaveAsImage), h(Separator),
    h(item.ChangeCanvasBackground), h(Separator), h(item.ClearCanvas), h(item.Help));
  const { Center, Hints } = WelcomeScreen;
  const welcome = h(WelcomeScreen, null,
    h(Hints.MenuHint), h(Hints.ToolbarHint), h(Hints.HelpHint),
    h(Center, null, h(Center.Heading, null, 'Draw here. It is saved as you go.')));

  let api!: ExcalidrawImperativeAPI;
  let draw!: () => void;
  const counts = ref({ all: 0, selected: 0 });
  function count() {
    const { selectedElementIds } = api.getAppState();
    const all = api.getSceneElements();
    counts.value = { all: all.length, selected: all.filter((e) => selectedElementIds[e.id]).length };
  }
  const root = createRoot(host);
  const ready = new Promise<void>((done) => {
    const props: ExcalidrawProps = {
      initialData: { ...start, libraryItems: library(), scrollToContent: true },
      excalidrawAPI: (given) => { api = given; },
      // The first call comes when the drawing is there; before, the canvas is empty.
      onChange: () => { done(); count(); changed(); },
      onLibraryChange: (items) => setStored(LIBRARY_KEY, JSON.stringify(items)),
      UIOptions: { canvasActions: { toggleTheme: false, loadScene: false, saveToActiveFile: false, export: false } },
    };
    draw = () => root.render(h(Excalidraw, { ...props, theme: theme() }, menu, welcome));
  });
  draw();
  const themes = new MutationObserver(draw);
  themes.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });

  const stopLibrary = onStoredElsewhere((key) => {
    const items = key === LIBRARY_KEY && library();
    if (items) void api.updateLibrary({ libraryItems: items, merge: false });
  });

  // Excalidraw hears Escape only while the focus is in its dialog.
  function onEscape(e: KeyboardEvent) {
    const button = e.key === 'Escape' && document.querySelector<HTMLElement>('.excalidraw-modal-container .Dialog__close');
    if (!button) return;
    e.preventDefault();
    e.stopPropagation();
    button.click();
  }
  document.addEventListener('keydown', onEscape, true);

  function close() {
    themes.disconnect();
    stopLibrary();
    document.removeEventListener('keydown', onEscape, true);
    root.unmount();
  }

  await ready;
  return {
    counts,
    shapes: () => api.getSceneElementsIncludingDeleted(),
    settings: () => {
      const { viewBackgroundColor, gridModeEnabled, gridSize, gridStep } = api.getAppState();
      return JSON.stringify([viewBackgroundColor, gridModeEnabled, gridSize, gridStep]);
    },
    text: () => serializeAsJSON(api.getSceneElements(), api.getAppState(), api.getFiles(), 'local'),
    add(theirs, common, takeSettings) {
      api.addFiles(Object.values(theirs.files ?? {}) as BinaryFileData[]);
      const color = takeSettings && theirs.appState?.viewBackgroundColor;
      api.updateScene({
        elements: together(common, api.getSceneElementsIncludingDeleted(), restoreElements(theirs.elements, null), api.getAppState()),
        ...(color ? { appState: { viewBackgroundColor: color } } : {}),
        captureUpdate: CaptureUpdateAction.NEVER,
      });
    },
    close,
  };
}
