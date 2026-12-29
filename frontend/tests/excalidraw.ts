// Stands in for Excalidraw, which needs a real browser: it holds shapes, counts
// their versions, reconciles by the version as the real one does, and takes
// what is dropped on it. A test file mocks four modules with what is here:
//
//   vi.mock('react', async () => (await import('../../tests/excalidraw')).react);
import type { Shape } from '../src/whiteboard/merge';

export interface Item { id: string; elements: Drawn[]; name?: string }
export type Drawn = Shape & { type?: string; x?: number; y?: number; width?: number; height?: number; text?: string; containerId?: string; frameId?: string };
interface Props {
  initialData: { elements: Drawn[]; appState?: object; libraryItems?: Item[] };
  theme: string;
  viewModeEnabled: boolean;
  excalidrawAPI: (api: unknown) => void;
  onChange: () => void;
  onLibraryChange: (items: Item[]) => void;
}

export const shape = (id: string, version = 1, more: Partial<Drawn> = {}): Drawn => ({ id, version, versionNonce: version * 7, ...more });

export class Board {
  static last: Board;
  shapes: Drawn[] = [];
  selected: Record<string, boolean> = {};
  color = 'white';
  library: Item[] = [];
  closed = false;
  /** How often the whole drawing was brought into view. */
  fits = 0;
  /** What was opened: a dialog, or a part of the side bar. */
  opened: string[] = [];
  /** Whether the last change can be undone. */
  undoable = false;
  /** Where something was dropped. */
  drops: { x: number; y: number }[] = [];
  props!: Props;
  constructor(readonly host: HTMLElement) { Board.last = this; }
  open(props: Props) {
    const first = !this.props;
    this.props = props;
    if (!first) return;
    this.library = props.initialData.libraryItems ?? [];
    this.host.innerHTML = '<div class="excalidraw"><canvas class="interactive"></canvas></div>';
    this.host.addEventListener('drop', (e) => this.dropped(e as DragEvent));
    props.excalidrawAPI({
      getSceneElementsIncludingDeleted: () => this.shapes,
      getSceneElements: () => this.shapes.filter((s) => !s.isDeleted),
      getAppState: () => ({ viewBackgroundColor: this.color, selectedElementIds: this.selected, scrollX: 0, scrollY: 0, zoom: { value: 1 } }),
      getFiles: () => ({}),
      addFiles: () => {},
      updateLibrary: async ({ libraryItems }: { libraryItems: Item[] }) => {
        this.library = libraryItems;
        props.onLibraryChange(libraryItems);
      },
      scrollToContent: () => { this.fits++; },
      toggleSidebar: ({ tab }: { tab: string }) => { this.opened.push(tab); },
      updateScene: ({ elements, appState, captureUpdate }: { elements?: Drawn[]; appState?: { viewBackgroundColor?: string; openDialog?: { name: string } }; captureUpdate?: number }) => {
        this.shapes = elements ?? this.shapes;
        this.color = appState?.viewBackgroundColor ?? this.color;
        if (appState?.openDialog) this.opened.push(appState.openDialog.name);
        this.undoable = captureUpdate === excalidraw.CaptureUpdateAction.IMMEDIATELY;
        props.onChange();
      },
    });
    queueMicrotask(() => { this.shapes = props.initialData.elements; props.onChange(); });
  }
  private dropped(e: DragEvent) {
    const { libraryItems } = JSON.parse(e.dataTransfer!.getData(excalidraw.MIME_TYPES.excalidrawlib)) as { libraryItems: Item[] };
    this.drops.push({ x: e.clientX, y: e.clientY });
    // Their middle comes to where they were dropped.
    const elements = libraryItems.flatMap((i) => i.elements);
    const [x1, y1, x2, y2] = excalidraw.getCommonBounds(elements);
    const [right, down] = [e.clientX - (x1 + x2) / 2, e.clientY - (y1 + y2) / 2];
    this.shapes = [...this.shapes, ...elements.map((s) => ({ ...s, x: (s.x ?? 0) + right, y: (s.y ?? 0) + down }))];
    this.props.onChange();
  }
  draw(id: string, more: Partial<Drawn> = {}) {
    const before = this.shapes.find((s) => s.id === id);
    this.shapes = [...this.shapes.filter((s) => s !== before), shape(id, (before?.version ?? 0) + 1, more)];
    this.props.onChange();
  }
  erase(id: string) {
    this.shapes = this.shapes.map((s) => (s.id === id ? { ...s, version: s.version + 1, isDeleted: true } : s));
    this.props.onChange();
  }
  select(...ids: string[]) {
    this.selected = Object.fromEntries(ids.map((id) => [id, true]));
    this.props.onChange();
  }
  ids() { return this.shapes.filter((s) => !s.isDeleted).map((s) => s.id).sort(); }
}

/** jsdom has none of these. */
export class Transfer {
  private data = new Map<string, string>();
  setData(type: string, text: string) { this.data.set(type, text); }
  getData(type: string) { return this.data.get(type) ?? ''; }
}
export class Drag extends MouseEvent {
  readonly dataTransfer: Transfer;
  constructor(type: string, init: MouseEventInit & { dataTransfer: Transfer }) {
    super(type, init);
    this.dataTransfer = init.dataTransfer;
  }
}

export const react = { createElement: (type: unknown, props: unknown) => ({ type, props }) };
export const reactDom = {
  createRoot: (host: HTMLElement) => {
    const board = new Board(host);
    return { render: (el: { props: Props }) => board.open(el.props), unmount: () => { Object.assign(board, { closed: true, shapes: [] }); } };
  },
};
let made = 0;
export const excalidraw = {
  Excalidraw: () => null, CaptureUpdateAction: { NEVER: 0, IMMEDIATELY: 1 }, MIME_TYPES: { excalidrawlib: 'library' },
  newElementWith: (s: Drawn, more: Partial<Drawn>) => ({ ...s, ...more, version: s.version + 1 }),
  restoreElements: (shapes: Drawn[]) => shapes,
  reconcileElements: (mine: Drawn[], theirs: Drawn[]) => {
    const all = new Map(theirs.map((s) => [s.id, s]));
    for (const s of mine) {
      const other = all.get(s.id);
      if (!other || s.version > other.version || (s.version === other.version && s.versionNonce < other.versionNonce)) all.set(s.id, s);
    }
    return [...all.values()];
  },
  serializeAsJSON: (elements: Drawn[], state: { viewBackgroundColor: string }) => JSON.stringify({ type: 'excalidraw', elements, appState: { viewBackgroundColor: state.viewBackgroundColor } }),
  serializeLibraryAsJSON: (libraryItems: Item[]) => JSON.stringify({ libraryItems }),
  loadLibraryFromBlob: async (file: Blob) => (JSON.parse(await file.text()) as { libraryItems: Item[] }).libraryItems,
  mergeLibraryItems: (mine: Item[], theirs: Item[]) => [...mine, ...theirs],
  convertToExcalidrawElements: (parts: Partial<Drawn>[]) => parts.map((p) => shape(`made-${++made}`, 1, p)),
  getCommonBounds: (elements: Drawn[]) => [
    Math.min(...elements.map((e) => e.x ?? 0)), Math.min(...elements.map((e) => e.y ?? 0)),
    Math.max(...elements.map((e) => (e.x ?? 0) + (e.width ?? 0))), Math.max(...elements.map((e) => (e.y ?? 0) + (e.height ?? 0))),
  ],
  exportToCanvas: async () => ({}),
  exportToSvg: async ({ appState }: { appState: { exportWithDarkMode: boolean } }) => {
    const picture = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    picture.dataset.dark = String(appState.exportWithDarkMode);
    return picture;
  },
  exportToBlob: async ({ elements }: { elements: Drawn[] }) => new Blob([elements.map((e) => e.id).join()], { type: 'image/png' }),
};
