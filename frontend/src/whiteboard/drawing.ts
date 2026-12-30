// An open drawing and its place on the server. It is saved soon
// after each change, over the version that it was made from; what another
// window has saved meanwhile is added to it, so that neither loses a shape.
// Where one drawing cannot have both, the drawing of this window is saved beside the other.
import { onBeforeUnmount, ref, shallowRef, type Ref } from 'vue';
import { ApiError, request } from '../api/client';
import { t } from '../i18n';
import { reason } from '../ui/action';
import { openCanvas, type Canvas, type Scene } from './canvas';
import { draftsOf, dropDrafts, dropNamed, keepDraft, type Draft } from './drafts';
import type { Drawing } from './drawings';
import { disagree, hasOther, versionsOf, type Versions } from './merge';

/** Saves when nothing has changed for a second, and during long work every ten. */
const QUIET = 1000;
const LONGEST = 10_000;
const FIRST_RETRY = 2000;
const LAST_RETRY = 30_000;
/** A request that outlives its page may not be larger. */
const OUTLIVES = 60_000;

/** Tells the other windows of this browser that a drawing was saved. */
interface SavedNote { address: string; version: string }

export type SaveState = 'saved' | 'saving' | 'failed';

/** What is in the file of a drawing, or null when that is none. */
function sceneOf(text: string): Scene | null {
  if (!text) return { elements: [] };
  try {
    const scene = JSON.parse(text) as Partial<Scene> | null;
    return Array.isArray(scene?.elements) ? scene as Scene : null;
  } catch {
    return null;
  }
}

/**
 * The address stays the same, also after the tab has gone to another workspace. savedBeside is
 * called with the drawing that has what this window could not add to the other version.
 */
export function useDrawing(host: Ref<HTMLElement | null>, address: string, savedBeside: (made: Drawing) => void) {
  const phase = ref<'loading' | 'ready' | 'failed'>('loading');
  const problem = ref('');
  const state = ref<SaveState>('saved');
  /** When this window has saved last. */
  const savedAt = ref(0);
  const shown = shallowRef<Canvas | null>(null);

  let canvas: Canvas | null = null;
  let left = false;
  let deleted = false;
  /** What is on the server, as far as this window knows. */
  let version = '';
  let common: Versions = {};
  let settings = '';
  /** Drafts that are in the drawing now, to drop when it is saved. */
  let added: string[] = [];

  let soon: ReturnType<typeof setTimeout> | undefined;
  let changedSince = 0;
  let retry = FIRST_RETRY;
  let retrying = false;

  const channel = typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel('wallfacer-whiteboard');

  const isDirty = () => !!canvas && (added.length > 0 || hasOther(canvas.shapes(), common) || canvas.settings() !== settings);
  const keep = () => keepDraft(address, { drawing: canvas!.text(), common });

  async function read(): Promise<{ drawing: Scene | null; at: string }> {
    const res = await request('GET', address);
    return { drawing: sceneOf(await res.text()), at: res.headers.get('ETag') ?? '' };
  }

  function put(text: string, more: RequestInit = {}) {
    return request('PUT', address, { ...more, headers: { 'Content-Type': 'application/json', ...(version ? { 'If-Match': version } : {}) }, body: text });
  }

  // One at a time, because each save starts from the version of the last.
  let turn = Promise.resolve();
  const inTurn = (work: () => Promise<void>) => (turn = turn.then(work));

  /** Where the server has kept what this window had saved, the text goes on from it. */
  async function saveBeside(text: string, from = '') {
    const res = await request('POST', `${address}/beside`, { headers: { 'Content-Type': 'application/json', ...(from ? { 'If-Match': from } : {}) }, body: text });
    savedBeside(await res.json() as Drawing);
  }

  /** Adds what others have saved, or an agent in its answer. */
  async function catchUp(answer = false) {
    const { drawing, at } = await read();
    if (left || !canvas || at === version) return;
    if (!drawing) {
      // What is on the screen takes the place of a file that is damaged.
      version = at;
      common = {};
      later();
      return;
    }
    let from = common;
    // An agent has not seen what was drawn since it began.
    const apart = answer ? isDirty() : disagree(common, canvas.shapes(), drawing.elements);
    if (apart) {
      from = versionsOf(canvas.shapes());
      const names = added;
      await saveBeside(canvas.text(), version);
      dropDrafts(address, names);
      if (left) return;
      added = [];
    }
    // While it was saved beside, the person may have gone on.
    const isMine = hasOther(canvas.shapes(), from);
    const takes = apart || canvas.settings() === settings;
    const has = canvas.add(drawing, from, { settings: takes, undoable: answer });
    version = at;
    // Excalidraw completes the shapes of an agent, which is no change to save.
    common = versionsOf(isMine ? drawing.elements : canvas.shapes());
    if (takes) settings = has;
  }

  /** The drafts that can be added to the drawing. Any other one is saved beside it. */
  async function addable(drawing: Scene, { names, drafts }: { names: string[]; drafts: Draft[] }) {
    const some: { names: string[]; drafts: Draft[] } = { names: [], drafts: [] };
    const there = [drawing.elements];
    for (const [i, draft] of drafts.entries()) {
      const shapes = sceneOf(draft.drawing)?.elements ?? [];
      if (there.some((other) => disagree(draft.common, shapes, other))) {
        await saveBeside(draft.drawing);
        dropNamed([names[i]!]);
      } else {
        some.names.push(names[i]!);
        some.drafts.push(draft);
        there.push(shapes);
      }
    }
    return some;
  }

  async function saveNow(): Promise<void> {
    clearTimeout(soon);
    changedSince = 0;
    retrying = false;
    if (!canvas || left || deleted) return;
    if (!isDirty()) {
      state.value = 'saved';
      return;
    }
    state.value = 'saving';
    const sent = { text: canvas.text(), common: versionsOf(canvas.shapes()), settings: canvas.settings(), added };
    try {
      for (let tries = 0; ; tries++) {
        try {
          const res = await put(sent.text);
          version = res.headers.get('ETag') ?? '';
          break;
        } catch (e) {
          if (left || tries === 4 || !(e instanceof ApiError && e.code === 'drawing_changed')) throw e;
          await catchUp();
          if (left) return;
          Object.assign(sent, { text: canvas.text(), common: versionsOf(canvas.shapes()), settings: canvas.settings(), added });
          if (!isDirty()) break;
        }
      }
      ({ common, settings } = sent);
      added = [];
      if (!left) dropDrafts(address, sent.added);
      channel?.postMessage({ address, version } satisfies SavedNote);
      retry = FIRST_RETRY;
      problem.value = '';
      state.value = 'saved';
      savedAt.value = Date.now();
      if (!left && isDirty()) later();
    } catch (e) {
      if (left) return;
      keep();
      problem.value = reason(e);
      state.value = 'failed';
      // A drawing that the server does not take is not sent again and again.
      if (e instanceof ApiError && e.status > 0 && e.status < 500) return;
      retrying = true;
      soon = setTimeout(save, retry);
      retry = Math.min(LAST_RETRY, retry * 2);
    }
  }
  const save = () => inTurn(saveNow);

  function later() {
    if (left || !canvas) return;
    changedSince ||= Date.now();
    clearTimeout(soon);
    soon = setTimeout(save, Math.max(0, Math.min(QUIET, changedSince + LONGEST - Date.now())));
  }
  // Excalidraw calls also when only the view has moved. A failed save has its
  // own time to be tried again, which a new change must not put off.
  function onChange() {
    if (retrying || !canvas) return;
    if (state.value === 'saved' && isDirty()) state.value = 'saving';
    later();
  }

  async function open() {
    phase.value = 'loading';
    problem.value = '';
    try {
      const { drawing, at } = await read();
      if (!drawing) throw new Error(t('Its file is damaged.'));
      const { names, drafts } = await addable(drawing, draftsOf(address));
      if (left || !host.value) return;
      const opened = await openCanvas(host.value, drawing, drafts, onChange);
      if (left) {
        opened.close();
        return;
      }
      canvas = shown.value = opened;
      version = at;
      common = versionsOf(drawing.elements);
      settings = canvas.settings();
      added = names;
      phase.value = 'ready';
      if (added.length) void save();
    } catch (e) {
      if (left) return;
      problem.value = reason(e);
      phase.value = 'failed';
    }
  }

  function onNote(e: MessageEvent<SavedNote>) {
    if (e.data.address === address && e.data.version !== version) lookAgain();
  }
  // Nothing is shown when it fails: the drawing stays, and the next save tells.
  const lookAgain = (answer = false) => void inTurn(async () => { try { await catchUp(answer); } catch { /* see above */ } });

  function onVisibility() {
    if (document.visibilityState !== 'hidden') lookAgain();
    else if (isDirty()) {
      keep();
      void save();
    }
  }
  /** The page is going away, and with it a request that is not marked to outlive it. */
  function onPageHide() {
    if (!isDirty()) return;
    keep();
    const text = canvas!.text();
    if (text.length < OUTLIVES) put(text, { keepalive: true }).then(() => dropDrafts(address, added), () => {});
  }
  function onBeforeUnload(e: BeforeUnloadEvent) {
    if (!isDirty() || keep()) return;
    e.preventDefault();
    e.returnValue = true;
  }

  channel?.addEventListener('message', onNote);
  document.addEventListener('visibilitychange', onVisibility);
  window.addEventListener('pagehide', onPageHide);
  window.addEventListener('beforeunload', onBeforeUnload);

  /** The drawing is not on the server any more, and nothing is saved in its place. */
  function forget() {
    deleted = true;
    dropDrafts(address, added);
  }

  // Another page of the console, or another drawing.
  onBeforeUnmount(() => {
    clearTimeout(soon);
    channel?.close();
    document.removeEventListener('visibilitychange', onVisibility);
    window.removeEventListener('pagehide', onPageHide);
    window.removeEventListener('beforeunload', onBeforeUnload);
    if (canvas && !deleted && isDirty()) {
      keep();
      const text = canvas.text();
      const names = added;
      // After a save that is under way, for the version that it brings. What
      // does not arrive stays a draft, and is added when the page opens again.
      void inTurn(async () => {
        try {
          await put(text);
          dropDrafts(address, names);
        } catch { /* see above */ }
      });
    }
    left = true;
    canvas?.close();
  });

  return { phase, problem, state, savedAt, canvas: shown, open, save, forget, /** Takes what an agent has drawn. */ takeAnswer: () => lookAgain(true) };
}
