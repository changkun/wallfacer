// The stand-in for the server: the routes that know the state, then the recording, and a
// refusal for all that would change something else.
import { nameOf, plainPath } from './address';
import { addressOfPicture, recorded } from './answers';
import { sourceOfArtifact } from './artifacts';
import { docText } from './docs';
import { noteMissing } from './missing';
import { notFound, notInDemo, Refusal } from './refusal';
import { events } from './routes/arrived';
import { chat } from './routes/chat';
import { folders } from './routes/folders';
import { notes } from './routes/notes';
import { rest } from './routes/rest';
import { shipping } from './routes/shipping';
import { type Demo, finder } from './routes/table';
import { tasks, verdicts } from './routes/tasks';
import { begin } from './streams';
import type { Asked, Given, StandIn } from './transport';

const find = finder(tasks, verdicts, chat, notes, shipping, folders, events, rest);

const json = (value: unknown, status = 200): Given => (value === null && status === 200
  ? { status: 204, body: null }
  : { status, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(value) });

async function document(slug: string, lang?: string): Promise<Given> {
  const text = await docText(slug, lang);
  if (text === undefined) throw notFound();
  return { status: 200, headers: { 'Content-Type': 'text/markdown; charset=utf-8' }, body: text };
}

async function fromRecording(name: string): Promise<Given> {
  const answer = await recorded(name);
  if (!answer) {
    noteMissing(`GET ${name}`);
    throw notFound();
  }
  const { status = 200, headers = {}, picture, text } = answer;
  if (picture) return { status, headers, body: await (await fetch(addressOfPicture(picture))).blob() };
  if (answer.json === undefined && text !== undefined) return { status, headers, body: text };
  return json(answer.json ?? null, status);
}

async function answer(demo: Demo, { method, path, query, body }: Asked): Promise<Given> {
  // The workspace itself is at the empty address.
  const plain = plainPath(path);
  const known = find(method, plain);
  if (known) return json(await known.answer(demo, { at: decoded(known.at), query, body: body as never }));
  if (method !== 'GET') throw notInDemo();
  const source = plain === '/explorer/file' && await sourceOfArtifact(query.get('path'));
  if (source) return source;
  const slug = /^\/api\/docs\/(.+)$/.exec(plain)?.[1];
  return slug ? document(decodeURIComponent(slug), query.get('lang') ?? undefined) : fromRecording(nameOf(path, query));
}

const decoded = (at: Record<string, string>) => Object.fromEntries(Object.entries(at).map(([name, value]) => [name, decodeURIComponent(value)]));

export const serverOf = (demo: Demo): StandIn => ({
  answer: (asked) => answer(demo, asked).catch((e: unknown) => {
    if (e instanceof Refusal) return e.given();
    console.error(e);
    return new Refusal(500, 'internal', 'The demo has made a mistake. Start it again.').given();
  }),
  follow(path, query, sink) {
    let stop: (() => void) | undefined;
    let over = false;
    void begin(demo, path, query, sink).then((end) => { if (over) end(); else stop = end; });
    return () => { over = true; stop?.(); };
  },
});
