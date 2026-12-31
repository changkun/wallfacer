// What a component test needs around the component: a server that answers, a
// router, and the document. Everything is taken down after the test.
import { EditorView } from '@codemirror/view';
import { createHead } from '@unhead/vue/client';
import { afterEach, expect, vi } from 'vitest';
import { createApp, h, nextTick, type App, type Component } from 'vue';
import { createPinia, disposePinia, setActivePinia, type Pinia } from 'pinia';
import { createMemoryHistory, createRouter, type RouteRecordRaw, type RouterHistory } from 'vue-router';
import type { WorkspaceState } from '../src/api/types';
import type { AutomationSwitches } from '../src/api/types.gen';
import { useConnection } from '../src/lib/connection';
import { inWorkspace, useOpenWorkspaceStore } from '../src/stores/openWorkspace';
import { addressOf, Refusal, together, WithHeaders, type Answers, type Asked } from './answers';

/**
 * An address as the tests write it: /tasks for one in the workspace that the tab
 * shows at that moment, and the whole of any other. So a request that goes to a
 * workspace that is not open has no answer, unless a test gives one for the whole
 * address, which then holds for this workspace whether it is open or not.
 */
function fromHere(path: string) {
  const here = inWorkspace('');
  return path.startsWith(`${here}/`) ? path.slice(here.length) : path === here ? '/' : path;
}

/** Has the tab show a workspace, as if it had been opened, or none for ''. */
export function openWorkspace(id = 'one', folders = ['/srv/app'], over: Partial<WorkspaceState> = {}) {
  useOpenWorkspaceStore().state = id ? aWorkspace(id, folders, over) : null;
}

/** The specs of each folder in its "specs", which is where they are when there are some. */
const specsOf = (folders: string[]) => Object.fromEntries(folders.map((f) => [f, { folder: 'specs', dir: `${f}/specs`, kept: 0 }]));

/** The switches of the automation, of which these are on. */
export const switched = (...on: (keyof AutomationSwitches)[]): AutomationSwitches => {
  const all = { autoimplement: false, repair: false, autosubmit: false, release: 'off' as const };
  return { ...all, ...Object.fromEntries(on.map((name) => [name, true])) };
};

/** What the server says about a workspace. */
export const aWorkspace = (id: string, folders: string[], over: Partial<WorkspaceState> = {}): WorkspaceState => ({
  workspace: { id, org: 'local', name: '', folders, programs: [], turns_alone: 5, workflow: 'implement', shipping: { land: 'here', release: 'none', command: '' }, shipping_of: {}, hooks: {}, hooks_of: {}, specs: { folder: '' }, specs_of: {}, specs_at: specsOf(folders), recorded: false, look_at: [], linear_teams: [], notes_hidden: false, organization: '', shown: false, team_board: '' },
  automation: switched(),
  automation_rows: ['autoimplement', 'autosubmit'], github: [], local: [], linear: false, parallel_limit: 5, watcher_health: [], unread_tasks: [], pages: `/kept/${id}/pages`, ...over,
});

/** Whether serve() has an answer. */
let served = (_call: string) => false;

export { Refusal, together, WithHeaders };
export type { Answer, Answers, Said } from './answers';

/**
 * Stands in for the server. Answers are looked up by "METHOD /path"; every call
 * is recorded. An answer goes out as JSON, and a Response as it is. Those in instead
 * take the place of the usual ones.
 */
export function serve<Call extends string, Other extends string = never>(usual: Answers<Call>, instead?: Answers<Other>) {
  const answers: Record<string, unknown> = together(usual, instead);
  served = (call) => addressOf(call, answers) !== undefined;
  const calls: { call: string; body: unknown; query: Record<string, string>; headers: Record<string, string> }[] = [];
  vi.stubGlobal('fetch', async (path: string, init: RequestInit = {}) => {
    const url = new URL(path, 'http://console');
    const call = `${init.method ?? 'GET'} ${fromHere(url.pathname)}`;
    // The connection of the page asks this before it tries again.
    if (call === 'GET /api/debug/health') return FakeSocket.there ? Response.json({}) : gone();
    const body = typeof init.body === 'string' ? JSON.parse(init.body) : init.body;
    calls.push({ call, body, query: Object.fromEntries(url.searchParams), headers: { ...init.headers as Record<string, string> } });
    const address = addressOf(call, answers) ?? addressOf(`${init.method ?? 'GET'} ${url.pathname}`, answers);
    if (address === undefined) return Response.json({ error: { code: 'unknown', message: `no answer for ${call}` } }, { status: 404 });
    const answer = answers[address];
    const got = await (typeof answer === 'function' ? (answer as (b: unknown, u: URL) => unknown)(body, url) : answer);
    if (got instanceof Response) return got.clone();
    if (got instanceof Refusal) {
      return Response.json({ error: { code: got.code, message: got.message, details: got.details } }, { status: got.status });
    }
    if (got instanceof WithHeaders) return Response.json(got.answer, { headers: got.headers });
    return Response.json(got ?? null);
  });
  return {
    calls,
    /** The bodies sent to one address. */
    sent: <Call extends string>(call: Asked<Call>) => calls.filter((c) => c.call === call).map((c) => c.body),
    /** From now on the server gives these in place of what it answered to the same calls. */
    answers: <Next extends string>(next: Answers<Next>) => { Object.assign(answers, next); },
  };
}

/** An answer that the test gives when it wants to. */
export function later<T>() {
  let give!: (value: T) => void;
  const answer = new Promise<T>((resolve) => { give = resolve; });
  return { answer, give };
}

/** What the server answers when it is not there; see serve. */
export const gone = () => { throw new TypeError('fetch failed'); };

/** The server goes away for longer than a moment, or comes back. */
export async function connection(is: 'away' | 'back') {
  useConnection().now(is === 'away' ? 'reconnecting' : 'ok');
  if (is === 'away') useConnection().offline = true;
  await settle();
}

/**
 * What the page follows over its one connection, to send on it. A stream that
 * serve() has an answer for gets that answer; any other stays open.
 */
export class FakeStream {
  static all: FakeStream[] = [];
  static of = (path: string) => FakeStream.all.filter((s) => s.url.startsWith(path)).at(-1)!;
  /** Those that are followed now. */
  static held = () => FakeStream.all.filter((s) => s.open);
  open = true;
  /** Where it comes from, as the calls of serve() are written. */
  url: string;
  constructor(public address: string, private socket: FakeSocket, public number: number) {
    this.url = fromHere(address);
    FakeStream.all.push(this);
  }
  send(name: string, data: unknown) {
    this.print(`${name === 'message' ? '' : `event: ${name}\n`}data: ${JSON.stringify(data)}\n\n`);
  }
  print(text: string | Uint8Array) {
    const bytes = typeof text === 'string' ? new TextEncoder().encode(text) : text;
    const piece = new Uint8Array(4 + bytes.length);
    new DataView(piece.buffer).setUint32(0, this.number);
    piece.set(bytes, 4);
    this.socket.says(piece.buffer);
  }
  begin(status = 200) { this.socket.says(JSON.stringify({ stream: this.number, status })); }
  end() {
    this.open = false;
    this.socket.says(JSON.stringify({ stream: this.number, ended: true }));
  }
}

/** The server at the other end of the connection. */
export class FakeSocket {
  static all: FakeSocket[] = [];
  /** Whether a server is there. */
  static there = true;
  static held = () => FakeSocket.all.filter((s) => s.up);
  up = true;
  onopen?: () => void;
  onmessage?: (e: { data: unknown }) => void;
  onclose?: (e: { code: number }) => void;
  constructor(public url: string) {
    FakeSocket.all.push(this);
    queueMicrotask(() => { if (FakeSocket.there) this.onopen?.(); else this.close(); });
  }
  send(message: string) {
    const { open, path, close } = JSON.parse(message) as { open?: number; path: string; close?: number };
    if (close) for (const s of FakeStream.all) if (s.number === close) s.open = false;
    if (open) void this.answer(new FakeStream(path, this, open));
  }
  says(data: unknown) { if (this.up) this.onmessage?.({ data }); }
  close() {
    if (!this.up) return;
    this.up = false;
    for (const s of FakeStream.all) if (s.open) s.open = false;
    queueMicrotask(() => this.onclose?.({ code: 1006 }));
  }
  private async answer(stream: FakeStream) {
    if (!served(`GET ${new URL(stream.url, 'http://console').pathname}`)) {
      stream.begin();
      return;
    }
    const answer = await fetch(stream.address);
    stream.begin(answer.status);
    try {
      for (const reader = answer.body?.getReader(); reader;) {
        const { value, done } = await reader.read();
        if (done) break;
        stream.print(value);
      }
      stream.end();
    } catch {
      this.close();
    }
  }
}

let apps: App[] = [];
/** What Vue warned about, such as a class that a component drops. The screen may look right in a test all the same. */
let warnings: string[] = [];
let pinias: Pinia[] = [];

/** Fresh stores, and the workspace "one" open; call it before a test fills one. */
export function stores() {
  const pinia = createPinia();
  pinias.push(pinia);
  setActivePinia(pinia);
  FakeStream.all = [];
  FakeSocket.all = [];
  FakeSocket.there = true;
  vi.stubGlobal('WebSocket', FakeSocket);
  openWorkspace();
  return pinia;
}

/** Shows a component at an address. Without routes there is one page, which is empty. Only a history of the browser knows what was before. */
export async function show(component: Component, options: { pinia: ReturnType<typeof stores>; props?: Record<string, unknown>; at?: string; routes?: readonly RouteRecordRaw[]; history?: RouterHistory }) {
  const router = createRouter({
    history: options.history ?? createMemoryHistory(),
    routes: options.routes ?? [{ path: '/:rest(.*)*', component: { template: '<div />' } }],
  });
  await router.push(options.at ?? '/board');
  const host = document.body.appendChild(document.createElement('div'));
  const app = createApp({ render: () => h(component, options.props) });
  app.config.warnHandler = (warning, _instance, trace) => { warnings.push(`${warning}${trace}`); };
  app.use(options.pinia);
  app.use(router);
  app.use(createHead());
  app.mount(host);
  apps.push(app);
  await settle();
  return { host, router };
}

let restoreWidth = () => {};
/** The window is this wide to the end of the test, and so is everything in it. */
export function windowIs(width: number) {
  restoreWidth();
  const spy = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(width);
  restoreWidth = () => spy.mockRestore();
  const limit = (query: string) => Number(/^\(max-width: (\d+)px\)$/.exec(query)?.[1] ?? -1);
  vi.stubGlobal('matchMedia', (query: string) => ({ matches: width <= limit(query), addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} }));
}

/** Pulls el with the mouse as far to the right as by says, and lets go unless told otherwise. */
export async function pull(el: Element, by: number, { hold = false } = {}) {
  const at = (name: string, clientX: number) => el.dispatchEvent(new PointerEvent(name, { clientX, clientY: 40, bubbles: true, cancelable: true }));
  at('pointerdown', 700);
  at('pointermove', 700 + by);
  if (!hold) at('pointerup', 700 + by);
  await settle();
}

/** Lets answers arrive and the page follow them. */
export async function settle() {
  for (let i = 0; i < 6; i++) await new Promise((r) => { setTimeout(r, 0); });
  await nextTick();
}

/** The words of an element without those that a screen reader leaves out. */
export function wordsOf(el: Element): string {
  const said = el.cloneNode(true) as Element;
  for (const mute of said.querySelectorAll('[aria-hidden="true"]')) mute.remove();
  return (said.textContent ?? '').replace(/\s+/g, ' ').trim();
}

/** What stands in an element, with a space between what is apart on the screen. */
export function textsIn(el: Element): string {
  const texts: string[] = [];
  const all = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  while (all.nextNode()) texts.push(all.currentNode.textContent!.replace(/\s+/g, ' ').trim());
  return texts.filter(Boolean).join(' ');
}

/** The control with that name, as a person or a screen reader would find it. */
export function control(name: string | RegExp, within: ParentNode = document): HTMLElement {
  const found = [...within.querySelectorAll<HTMLElement>('button, summary, a, [role="option"], [role^="menuitem"], [role="switch"]')].find((el) => {
    const label = (el.getAttribute('aria-label') ?? wordsOf(el)).replace(/\s+/g, ' ').trim();
    return typeof name === 'string' ? label === name : name.test(label);
  });
  if (!found) throw new Error(`no control named ${name} in ${(within as HTMLElement).innerHTML ?? document.body.innerHTML}`);
  return found;
}

export async function press(name: string | RegExp, within?: ParentNode) {
  const button = control(name, within);
  if ((button as HTMLButtonElement).disabled) throw new Error(`${name} is disabled`);
  button.click();
  await settle();
}

/** The editor of a field for Markdown. */
const editorOf = (field: Element) => EditorView.findFromDOM(field as HTMLElement);

/** A field, by the name a person reads or hears. */
export function field(name: string, within: ParentNode = document): HTMLElement {
  const named = (el: Element) => el.getAttribute('aria-label') ?? (el.closest('label')?.querySelector('span')?.textContent ?? '');
  const found = [...within.querySelectorAll<HTMLElement>('input, textarea, [role="textbox"]')].find((el) => named(el).trim() === name);
  if (!found) throw new Error(`no field named ${name}`);
  return found;
}

/** The part of the text of a field for Markdown that typing replaces. */
export function selectedIn(el: Element): string {
  const { from, to } = editorOf(el)!.state.selection.main;
  return textIn(el).slice(from, to);
}

/** What a field holds. */
export const textIn = (el: Element) => editorOf(el)?.state.sliceDoc() ?? (el as HTMLInputElement).value;

/** Puts a text into a field in place of what it has, and leaves it. */
export async function fill(field: Element, text: string) {
  const editor = editorOf(field);
  if (editor) {
    editor.dispatch({ changes: { from: 0, to: editor.state.doc.length, insert: text }, selection: { anchor: text.length }, userEvent: 'input.type' });
    return settle();
  }
  (field as HTMLInputElement).value = text;
  field.dispatchEvent(new Event('input', { bubbles: true }));
  field.dispatchEvent(new Event('change', { bubbles: true }));
  await settle();
}

export async function key(target: EventTarget, name: string, init: KeyboardEventInit = {}) {
  target.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true, ...init }));
  await settle();
}

export const alerts = () => [...document.querySelectorAll('[role="alert"]')].map((el) => el.textContent!.replace(/\s+/g, ' ').trim());

afterEach(() => {
  for (const app of apps) app.unmount();
  apps = [];
  // The timers of a store would go on and ask the server of the next test. An action
  // of such a store also makes its Pinia the active one, which useStore() then finds.
  for (const pinia of pinias) disposePinia(pinia);
  pinias = [];
  document.body.innerHTML = '';
  localStorage.clear();
  sessionStorage.clear();
  vi.unstubAllGlobals();
  restoreWidth();
  const found = warnings;
  warnings = [];
  expect(found).toEqual([]);
});
