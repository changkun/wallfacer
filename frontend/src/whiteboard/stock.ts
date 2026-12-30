// The shapes that are ready to be put into a drawing: those that come with the
// console, and the person's own. The own ones are what Excalidraw calls its
// library, which it keeps nowhere by itself.
import type { ExcalidrawElement } from '@excalidraw/excalidraw/element/types';
import type { ExcalidrawImperativeAPI, LibraryItem, LibraryItems } from '@excalidraw/excalidraw/types';
import { shallowRef, type Ref } from 'vue';
import { t } from '../i18n';
import { getStored, onStoredElsewhere, setStored } from '../lib/storage';
import { partsOf, SYMBOLS, type Symbol } from './symbols';

export type Excalidraw = typeof import('@excalidraw/excalidraw');

export interface Ready {
  id: string;
  name: string;
  /** Other words to find it by. */
  also: string;
  elements: readonly ExcalidrawElement[];
  /** What a list shows of it: without the name, which stands below. */
  face: readonly ExcalidrawElement[];
}

export interface Group { group: string; shapes: Ready[] }

export interface Stock {
  /** Those that come with the console. */
  groups: () => Promise<Group[]>;
  own: Readonly<Ref<Ready[]>>;
  /** Keeps shapes of the drawing as one of the person's own. */
  keep: (elements: readonly ExcalidrawElement[]) => Promise<void>;
  remove: (id: string) => Promise<void>;
  /** Adds the shapes of a library file of Excalidraw. */
  addFile: (file: File) => Promise<void>;
  /** A shape as Excalidraw takes it when it is dropped on the drawing. */
  dropped: (shape: Ready) => { type: string; data: string };
  picture: (shape: Ready, dark: boolean) => Promise<SVGSVGElement>;
}

// It belongs to the person and not to a workspace.
const KEY = 'wallfacer-whiteboard-library';

export function storedLibrary(): LibraryItems {
  try { return JSON.parse(getStored(KEY) ?? '') as LibraryItems; } catch { return []; }
}

export function openStock(excalidraw: Excalidraw, api: () => ExcalidrawImperativeAPI): Stock & { changed: (items: LibraryItems) => void; close: () => void } {
  const items = shallowRef<LibraryItems>(storedLibrary());
  const own = shallowRef<Ready[]>(items.value.map(ownShape));

  /** Excalidraw tells of every change, also of one that it made by its own menu. */
  function changed(now: LibraryItems) {
    items.value = now;
    own.value = now.map(ownShape);
    setStored(KEY, JSON.stringify(now));
  }
  const replace = async (libraryItems: LibraryItems) => { await api().updateLibrary({ libraryItems, merge: false }); };
  const close = onStoredElsewhere((key) => { if (key === KEY) void replace(storedLibrary()); });

  function ready(symbol: Symbol): Ready {
    const made = excalidraw.convertToExcalidrawElements(partsOf(symbol), { regenerateIds: true }) as ExcalidrawElement[];
    const single = made.filter((e) => !('containerId' in e && e.containerId)).length === 1;
    const elements = single ? made : made.map((e) => ({ ...e, groupIds: [symbol.id] }));
    return { id: symbol.id, name: symbol.name, also: symbol.also ?? '', elements, face: symbol.worded ? elements : elements.slice(0, -1) };
  }

  /**
   * Excalidraw measures words when a shape is made, and loads the letters of its hand when
   * something is drawn with them. Without this the words of the first shapes are too narrow.
   */
  async function loadLetters() {
    const words = SYMBOLS.flatMap(({ symbols }) => symbols.flatMap(partsOf)).filter((part) => part.type === 'text');
    await excalidraw.exportToCanvas({ elements: excalidraw.convertToExcalidrawElements(words), files: null });
  }
  async function groups(): Promise<Group[]> {
    await loadLetters();
    return SYMBOLS.map(({ group, symbols }) => ({ group, shapes: symbols.map(ready) }));
  }

  return {
    groups,
    own, changed, close,
    keep: (elements) => replace([
      { id: crypto.randomUUID(), status: 'unpublished', created: Date.now(), elements: structuredClone(elements) as LibraryItem['elements'] }, ...items.value,
    ]),
    remove: (id) => replace(items.value.filter((i) => i.id !== id)),
    async addFile(file) {
      let added: LibraryItems;
      try { added = await excalidraw.loadLibraryFromBlob(file, 'unpublished'); } catch { throw new Error(t('“{0}” is not an Excalidraw library.', file.name)); }
      await replace(excalidraw.mergeLibraryItems(items.value, added));
    },
    dropped: ({ id, elements }) => ({
      type: excalidraw.MIME_TYPES.excalidrawlib,
      data: excalidraw.serializeLibraryAsJSON([{ id, status: 'unpublished', created: 0, elements: elements as LibraryItem['elements'] }]),
    }),
    picture: ({ face }, dark) => excalidraw.exportToSvg({
      elements: face as Parameters<Excalidraw['exportToSvg']>[0]['elements'], files: null, exportPadding: 4, skipInliningFonts: true,
      appState: { exportBackground: false, exportWithDarkMode: dark },
    }),
  };
}

/** A library has no names, or hardly ever: what is written in a shape names it. */
function ownShape(item: LibraryItem): Ready {
  const words = item.elements.map((e) => (e.type === 'text' ? e.text.trim().replace(/\s+/g, ' ') : '')).find(Boolean);
  return { id: item.id, name: item.name || words || t('Shape'), also: '', elements: item.elements, face: item.elements };
}
