// What a component test needs around the component: a server that answers, a
// router, and the document. Everything is taken down after the test.
import { afterEach, vi } from 'vitest';
import { createApp, h, nextTick, type App, type Component } from 'vue';
import { createPinia, setActivePinia } from 'pinia';
import { createMemoryHistory, createRouter } from 'vue-router';
import { useConnection } from '../src/lib/connection';

type Answer = unknown | ((body: never, url: URL) => unknown);

/** What the server answers when it refuses. */
export class Refusal {
  constructor(public status: number, public message: string, public code = 'failed', public details: Record<string, unknown> = {}) {}
}

/**
 * Stands in for the server. Answers are looked up by "METHOD /path"; every call
 * is recorded. An answer goes out as JSON, and a Response as it is.
 */
export function serve(answers: Record<string, Answer>) {
  const calls: { call: string; body: unknown; query: Record<string, string>; headers: Record<string, string> }[] = [];
  vi.stubGlobal('fetch', async (path: string, init: RequestInit = {}) => {
    const url = new URL(path, 'http://console');
    const call = `${init.method ?? 'GET'} ${url.pathname}`;
    const body = typeof init.body === 'string' ? JSON.parse(init.body) : undefined;
    calls.push({ call, body, query: Object.fromEntries(url.searchParams), headers: { ...init.headers as Record<string, string> } });
    if (!(call in answers)) return Response.json({ error: { code: 'unknown', message: `no answer for ${call}` } }, { status: 404 });
    const answer = answers[call];
    const got = await (typeof answer === 'function' ? (answer as (b: unknown, u: URL) => unknown)(body, url) : answer);
    if (got instanceof Response) return got.clone();
    if (got instanceof Refusal) {
      return Response.json({ error: { code: got.code, message: got.message, details: got.details } }, { status: got.status });
    }
    return Response.json(got ?? null);
  });
  return {
    calls,
    /** The bodies sent to one address. */
    sent: (call: string) => calls.filter((c) => c.call === call).map((c) => c.body),
  };
}

/** What the server answers when it is not there; see serve. */
export const gone = () => { throw new TypeError('fetch failed'); };

/** The server goes away for longer than a moment, or comes back. */
export async function connection(is: 'away' | 'back') {
  useConnection().now(is === 'away' ? 'reconnecting' : 'ok');
  if (is === 'away') useConnection().offline = true;
  await settle();
}

/** The live streams the page has opened, to send events on them. */
export class FakeEventSource {
  static all: FakeEventSource[] = [];
  static of = (path: string) => FakeEventSource.all.filter((s) => s.url.startsWith(path)).at(-1)!;
  static readonly CLOSED = 2;
  readyState = 1;
  onopen?: () => void;
  onerror?: () => void;
  onmessage?: (e: MessageEvent) => void;
  private listeners = new Map<string, (e: MessageEvent) => void>();
  constructor(public url: string) { FakeEventSource.all.push(this); }
  addEventListener(name: string, fn: (e: MessageEvent) => void) { this.listeners.set(name, fn); }
  removeEventListener(name: string) { this.listeners.delete(name); }
  close() { this.readyState = FakeEventSource.CLOSED; }
  send(name: string, data: unknown) {
    const event = new MessageEvent(name, { data: JSON.stringify(data) });
    if (name === 'message') this.onmessage?.(event);
    else this.listeners.get(name)?.(event);
  }
}

let apps: App[] = [];

/** Fresh stores; call it before a test fills one. */
export function stores() {
  const pinia = createPinia();
  setActivePinia(pinia);
  FakeEventSource.all = [];
  vi.stubGlobal('EventSource', FakeEventSource);
  return pinia;
}

/** Shows a component at an address. */
export async function show(component: Component, options: { pinia: ReturnType<typeof stores>; props?: Record<string, unknown>; at?: string }) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/:rest(.*)*', component: { template: '<div />' } }],
  });
  await router.push(options.at ?? '/board');
  const host = document.body.appendChild(document.createElement('div'));
  const app = createApp({ render: () => h(component, options.props) });
  app.use(options.pinia);
  app.use(router);
  app.mount(host);
  apps.push(app);
  await settle();
  return { host, router };
}

/** Lets answers arrive and the page follow them. */
export async function settle() {
  for (let i = 0; i < 6; i++) await new Promise((r) => { setTimeout(r, 0); });
  await nextTick();
}

/** The control with that name, as a person or a screen reader would find it. */
export function control(name: string | RegExp, within: ParentNode = document): HTMLElement {
  const found = [...within.querySelectorAll<HTMLElement>('button, a, [role="option"], [role^="menuitem"], [role="switch"]')].find((el) => {
    const label = (el.getAttribute('aria-label') ?? el.textContent ?? '').replace(/\s+/g, ' ').trim();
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

/** Types into a field and leaves it. */
export async function fill(field: HTMLInputElement, text: string) {
  field.value = text;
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
  document.body.innerHTML = '';
  localStorage.clear();
  vi.unstubAllGlobals();
});
