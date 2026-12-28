// The Excalidraw canvas. It is a React component, so a React root is put into
// one element of the page. React and Excalidraw are large and need a browser:
// they are loaded when a whiteboard is opened, and not with the console.
import type { ExcalidrawElement, OrderedExcalidrawElement } from '@excalidraw/excalidraw/element/types';
import type { RemoteExcalidrawElement } from '@excalidraw/excalidraw/data/reconcile';
import type { AppState, BinaryFileData, BinaryFiles, ExcalidrawImperativeAPI, ExcalidrawProps } from '@excalidraw/excalidraw/types';
import { ref, type Ref } from 'vue';
import type { Draft } from './drafts';
import { withoutDeleted, type Shape, type Versions } from './merge';
import { openStock, storedLibrary, type Ready, type Stock } from './stock';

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
  stock: Stock;
  /** Whether the console is dark, and the drawing with it. */
  dark: Readonly<Ref<boolean>>;
  /** Puts a shape where nothing is drawn, as near to the middle of the screen as there is room. */
  put: (shape: Ready) => void;
  /** How many shapes are on the canvas, and how many of them are selected. */
  counts: Readonly<Ref<{ all: number; selected: number }>>;
  /** What is selected, or everything. */
  meant: () => readonly ExcalidrawElement[];
  /** That as a picture. */
  picture: () => Promise<Blob>;
  close: () => void;
}

/** The longer side of a picture, in pixels. A model reads no more of it. */
const PICTURE = 2400;
/** The room that is left beside a shape. */
const BETWEEN = 40;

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
    h(Center, null, h(Center.Heading, null, 'Draw here, or take a shape from Shapes. It is saved as you go.')));

  let api!: ExcalidrawImperativeAPI;
  let draw!: () => void;
  const stock = openStock(excalidraw, () => api);
  const counts = ref({ all: 0, selected: 0 });
  function count() {
    const { selectedElementIds } = api.getAppState();
    const all = api.getSceneElements();
    counts.value = { all: all.length, selected: all.filter((e) => selectedElementIds[e.id]).length };
  }
  const root = createRoot(host);
  const ready = new Promise<void>((done) => {
    const props: ExcalidrawProps = {
      initialData: { ...start, libraryItems: storedLibrary(), scrollToContent: true },
      excalidrawAPI: (given) => { api = given; },
      // The first call comes when the drawing is there; before, the canvas is empty.
      onChange: () => { done(); count(); changed(); },
      onLibraryChange: stock.changed,
      UIOptions: { canvasActions: { toggleTheme: false, loadScene: false, saveToActiveFile: false, export: false } },
    };
    draw = () => root.render(h(Excalidraw, { ...props, theme: theme() }, menu, welcome));
  });
  draw();
  const dark = ref(theme() === 'dark');
  const themes = new MutationObserver(() => {
    dark.value = theme() === 'dark';
    draw();
  });
  themes.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });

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
    stock.close();
    document.removeEventListener('keydown', onEscape, true);
    root.unmount();
  }

  /** The middle of what is on the screen, or the next place to the right of it where nothing is drawn. */
  function freePlace(shape: Ready) {
    const { left, top, width, height } = host.getBoundingClientRect();
    const { scrollX, scrollY, zoom } = api.getAppState();
    const boundsOf = (elements: readonly ExcalidrawElement[]) => excalidraw.getCommonBounds(elements);
    const [x1, y1, x2, y2] = boundsOf(shape.elements);
    const [wide, high] = [x2 - x1 + BETWEEN, y2 - y1 + BETWEEN];
    const y = height / 2 / zoom.value - scrollY;
    const taken = api.getSceneElements().map((e) => boundsOf([e])).filter(([, up, , down]) => up < y + high / 2 && down > y - high / 2);
    let x = width / 2 / zoom.value - scrollX;
    for (const [from, , to] of taken.sort((a, b) => a[0] - b[0])) if (from < x + wide / 2 && to > x - wide / 2) x = to + wide / 2;
    // Farther than the edge nobody would see it.
    const onScreen = Math.min((x + scrollX) * zoom.value, width - BETWEEN);
    return { clientX: left + onScreen, clientY: top + height / 2 };
  }
  /** A press is a drop in a free place. */
  function put(shape: Ready) {
    const { type, data } = stock.dropped(shape);
    const dataTransfer = new DataTransfer();
    dataTransfer.setData(type, data);
    host.querySelector('.excalidraw canvas.interactive')?.dispatchEvent(new DragEvent('drop', {
      bubbles: true, cancelable: true, dataTransfer, ...freePlace(shape),
    }));
  }

  /** With what belongs to a selected shape: its words, and what is in a frame. */
  function meant(): readonly ExcalidrawElement[] {
    const all = api.getSceneElements();
    const { selectedElementIds: selected } = api.getAppState();
    const some = all.filter((e) => selected[e.id] || (e.frameId && selected[e.frameId]) || ('containerId' in e && e.containerId && selected[e.containerId]));
    return some.length ? some : all;
  }
  const picture = () => excalidraw.exportToBlob({
    elements: meant() as Parameters<typeof excalidraw.exportToBlob>[0]['elements'], files: api.getFiles(), mimeType: 'image/png', exportPadding: 16,
    appState: { exportBackground: true, viewBackgroundColor: api.getAppState().viewBackgroundColor },
    getDimensions(width: number, height: number) {
      const scale = Math.min(2, PICTURE / Math.max(width, height));
      return { width: width * scale, height: height * scale, scale };
    },
  });

  await ready;
  return {
    stock, dark, put, counts, meant, picture,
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
