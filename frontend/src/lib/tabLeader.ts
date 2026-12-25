// The live streams of the server, shared between the tabs of a browser.
//
// A browser opens about six connections to one server, and a stream holds one
// for as long as a page is open. With a few tabs none would be left for
// anything else. So the tabs that listen to the same stream elect one of them
// to hold it, and that one passes every event on to the others over a
// BroadcastChannel. Each stream has an election of its own, because the tabs
// show different pages. When the holder goes, another takes its place.

const CHANNEL = 'wallfacer-sse-relay';
const ELECTION_MS = 250;

type Handler = (data: unknown, lastEventId: string | null) => void;

interface Message {
  type: 'who-is-leader' | 'i-am-leader' | 'leader-leaving' | 'sse';
  /** The address of the stream it is about. */
  stream: string;
  event?: string;
  data?: unknown;
  lastEventId?: string | null;
}

interface Election {
  leader: boolean;
  timer?: ReturnType<typeof setTimeout>;
  /** The pages of this tab that listen, told when the tab becomes the holder. */
  members: Set<() => void>;
  handlers: Map<string, Set<Handler>>;
}

const elections = new Map<string, Election>();
const post = (message: Message) => channel?.postMessage(message);

function lead(election: Election) {
  election.leader = true;
  for (const promoted of election.members) promoted();
}

function run(stream: string, election: Election) {
  clearTimeout(election.timer);
  election.timer = setTimeout(() => {
    election.timer = undefined;
    // Said aloud, so that another tab whose time is about to run out gives way.
    post({ type: 'i-am-leader', stream });
    lead(election);
  }, ELECTION_MS);
  post({ type: 'who-is-leader', stream });
}

function onMessage({ data: message }: MessageEvent<Message>) {
  const election = message?.stream ? elections.get(message.stream) : undefined;
  if (!election) return;
  if (message.type === 'who-is-leader') {
    if (election.leader) post({ type: 'i-am-leader', stream: message.stream });
  } else if (message.type === 'i-am-leader') {
    clearTimeout(election.timer);
    election.timer = undefined;
  } else if (message.type === 'leader-leaving') {
    // Not all at once, or each would claim the stream at the same moment.
    if (election.leader) return;
    clearTimeout(election.timer);
    election.timer = setTimeout(() => run(message.stream, election), Math.floor(Math.random() * 150));
  } else if (!election.leader) {
    for (const handler of election.handlers.get(message.event ?? '') ?? []) handler(message.data, message.lastEventId ?? null);
  }
}

// Without a BroadcastChannel every tab holds its streams itself.
const channel = typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel(CHANNEL);
if (channel) {
  channel.onmessage = onMessage;
  if (typeof window !== 'undefined') {
    // The browser closes the channel with the page. Until then a stream can
    // still bring an event, which would fail on a closed one.
    window.addEventListener('pagehide', () => {
      for (const [stream, election] of elections) {
        if (!election.leader) continue;
        election.leader = false;
        post({ type: 'leader-leaving', stream });
      }
    });
  }
}

/** What a page has of a stream that it shares with other tabs. */
export interface Shared {
  /** Whether this tab has to open the stream. */
  isLeader: () => boolean;
  /** Passes an event on to the other tabs. */
  relay: (event: string, data: unknown, lastEventId: string | null) => void;
  /** Listens to what the holder passes on, until the function it returns is called. */
  listen: (event: string, handler: Handler) => () => void;
  leave: () => void;
}

/** Joins the tabs that listen to a stream. onPromoted is called when this one has to hold it. */
export function share(stream: string, onPromoted: () => void): Shared {
  let election = elections.get(stream);
  if (!election) {
    election = { leader: !channel, members: new Set(), handlers: new Map() };
    elections.set(stream, election);
    if (channel) run(stream, election);
  }
  const mine = election;
  mine.members.add(onPromoted);

  return {
    isLeader: () => mine.leader,
    relay: (event, data, lastEventId) => { if (mine.leader) post({ type: 'sse', stream, event, data, lastEventId }); },
    listen(event, handler) {
      const handlers = mine.handlers.get(event) ?? new Set();
      mine.handlers.set(event, handlers.add(handler));
      return () => { handlers.delete(handler); };
    },
    leave() {
      mine.members.delete(onPromoted);
      if (mine.members.size || elections.get(stream) !== mine) return;
      clearTimeout(mine.timer);
      if (mine.leader) post({ type: 'leader-leaving', stream });
      elections.delete(stream);
    },
  };
}
