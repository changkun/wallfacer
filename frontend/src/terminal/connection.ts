// The connection to the shells of the server: one WebSocket, over which several
// shells take turns. It keeps what each has written, so that a tab can be drawn
// again, and dials again when the connection is lost.
import { computed, ref, shallowReactive } from 'vue';
import { withAuthToken } from '../api/client';
import { fromServer, t } from '../i18n';
import { inWorkspace } from '../stores/openWorkspace';

/** Bytes kept of each shell. */
const KEPT = 100_000;
const FIRST_RETRY_MS = 1000;
const LONGEST_RETRY_MS = 30_000;

/** The screen the output is drawn on. */
export interface Screen {
  size: () => { cols: number; rows: number };
  write: (data: Uint8Array | string) => void;
  clear: () => void;
  focus: () => void;
  /** The shells run in the consoles of this build of Windows. */
  onWindows: (build: number) => void;
}

interface Shell {
  id: string;
  label: string;
  /** Where it began. */
  cwd: string;
  output: Uint8Array[];
}

type Message =
  | { type: 'sessions'; sessions?: { id: string; cwd: string; active?: boolean }[]; windows_build?: number }
  | { type: 'session_exited' | 'session_closed' | 'session_created' | 'session_switched'; session: string }
  | { type: 'error'; data?: string };

/** Text as the server expects it: UTF-8, then base64. */
export function encode(text: string): string {
  return btoa(Array.from(new TextEncoder().encode(text), (b) => String.fromCharCode(b)).join(''));
}

const note = (text: string) => `\r\n\x1b[33m${text}\x1b[0m\r\n`;

export function useTerminalConnection(screen: Screen, onEnd: () => void) {
  const shells = ref<Shell[]>([]);
  const activeId = ref('');
  const tabs = computed(() => shells.value.map(({ id, label, cwd }) => ({ id, label, cwd, active: id === activeId.value })));

  // The shells stay in their workspace when the tab goes to another one.
  const address = `${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}${inWorkspace('/terminal/ws')}`;
  let socket: WebSocket | null = null;
  let retry: ReturnType<typeof setTimeout> | undefined;
  let retryMs = FIRST_RETRY_MS;
  let opened = 0;
  // Whether a person has asked for what comes next. A connection that comes back
  // by itself must not take the focus from what they are writing meanwhile.
  let asked = false;

  function send(message: Record<string, unknown>) {
    if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify(message));
  }

  function keep(data: Uint8Array) {
    const output = shells.value.find((s) => s.id === activeId.value)?.output;
    if (!output) return;
    output.push(data);
    let size = output.reduce((n, d) => n + d.length, 0);
    while (size > KEPT && output.length > 1) size -= output.shift()!.length;
  }

  function show(id: string) {
    if (id === activeId.value) return;
    const first = activeId.value === '';
    activeId.value = id;
    // After a new connection the text of the lost shell stays above the new one.
    if (!first) {
      screen.clear();
      for (const data of shells.value.find((s) => s.id === id)?.output ?? []) screen.write(data);
    }
    if (asked) screen.focus();
  }

  function receive(message: Message) {
    if (message.type === 'error') {
      screen.write(note(message.data ? fromServer(message.data) : t('The terminal reported an error.')));
    } else if (message.type === 'sessions') {
      if (message.windows_build) screen.onWindows(message.windows_build);
      const known = new Map(shells.value.map((s) => [s.id, s]));
      const list = message.sessions ?? [];
      shells.value = list.map(({ id, cwd }) => known.get(id) ?? { id, cwd, label: t('Shell {0}', ++opened), output: shallowReactive([]) });
      const active = list.find((s) => s.active);
      if (active) show(active.id);
    }
  }

  function dial() {
    clearTimeout(retry);
    retry = undefined;
    if (socket) return;
    const { cols, rows } = screen.size();
    const dialed = new WebSocket(withAuthToken(`${address}?cols=${cols}&rows=${rows}`));
    socket = dialed;
    dialed.binaryType = 'arraybuffer';
    dialed.onopen = () => {
      retryMs = FIRST_RETRY_MS;
      resize();
      if (asked) screen.focus();
    };
    dialed.onmessage = ({ data }) => {
      if (data instanceof ArrayBuffer) {
        const bytes = new Uint8Array(data);
        screen.write(bytes);
        keep(bytes);
        return;
      }
      try { receive(JSON.parse(data)); } catch { /* not a message of this protocol */ }
    };
    dialed.onclose = ({ code }) => {
      if (socket !== dialed) return;
      socket = null;
      const running = shells.value.length > 0;
      shells.value = [];
      activeId.value = '';
      // The server closes like this when the last shell has ended.
      if (code === 1000) {
        opened = 0;
        onEnd();
        return;
      }
      if (running) screen.write(note(t('The connection was lost, and with it the shell. Connecting again…')));
      asked = false;
      retry = setTimeout(dial, retryMs);
      retryMs = Math.min(retryMs * 2, LONGEST_RETRY_MS);
    };
  }

  function connect(focus = true) {
    asked = focus;
    dial();
  }

  function disconnect() {
    clearTimeout(retry);
    const old = socket;
    socket = null;
    old?.close();
  }

  function resize() {
    send({ type: 'resize', ...screen.size() });
  }

  return {
    tabs, connect, disconnect, resize,
    connected: () => socket !== null,
    input: (text: string) => send({ type: 'input', data: encode(text) }),
    /** Opens a shell in a folder of the workspace, or in the first one. */
    add: (cwd?: string) => { asked = true; send({ type: 'create_session', cwd }); },
    select: (id: string) => { asked = true; if (id === activeId.value) screen.focus(); else send({ type: 'switch_session', session: id }); },
    close: (id: string) => { asked = true; send({ type: 'close_session', session: id }); },
  };
}
