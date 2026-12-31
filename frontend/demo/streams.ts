// What the console follows: the events of the state, and what agents write.
import { nameOf, plainPath } from './address';
import { recorded } from './answers';
import { eventText } from './channels';
import { printed } from './exampleApp';
import { noteMissing } from './missing';
import type { Demo } from './routes/table';
import type { Sink } from './transport';

/** The first events of a stream, with the state in place of what was recorded of it. */
async function beginning({ world }: Demo, name: string): Promise<string> {
  if (name === '/git/stream') return eventText('message', [world.branch]);
  const text = (await recorded(name))?.stream ?? '';
  if (name !== '/tasks/stream') return text;
  const now: Record<string, unknown> = { snapshot: world.tasks, counts: world.counts(), agents: world.agents(), workspace: world.workspace, projects: [world.project], previews: world.previews };
  return text.split(/(?<=\n\n)/).map((block) => {
    const event = /^event: (\w+)$/m.exec(block)?.[1] ?? '';
    return event in now ? `${/^id: .*\n/.exec(block)?.[0] ?? ''}${eventText(event, now[event])}` : block;
  }).join('');
}

/** These stay open, and most of them have nothing more to say. */
const EVENTS = ['/tasks/stream', '/specs/stream', '/git/stream', '/comments/stream', '/api/notices/stream', '/api/schedule/stream'];
/** These say first that they look. */
const WATCHED = ['/explorer/stream', '/explorer/file/stream'];

/** Begins a stream. What it returns ends it. */
export async function begin(demo: Demo, path: string, query: URLSearchParams, sink: Sink): Promise<() => void> {
  const plain = plainPath(path);
  if (WATCHED.includes(plain)) {
    sink.begin(200);
    sink.text(eventText('connected', {}));
    return () => {};
  }
  if (EVENTS.includes(plain)) {
    const first = await beginning(demo, plain);
    sink.begin(200);
    if (first) sink.text(first);
    return demo.world.channels.listen(plain, sink.text);
  }
  const app = /^\/previews\/([^/]+)\/output$/.exec(plain)?.[1];
  if (app) {
    sink.begin(200);
    sink.text(printed(app));
    return () => {};
  }
  if (plain === '/agent/messages/stream') return demo.talk.output(query.get('thread') ?? '').follow(sink);
  const task = /^\/tasks\/([^/]+)\/logs$/.exec(plain)?.[1];
  if (task && (query.get('format') === 'events' || demo.world.outputs.has(task))) return (await demo.world.outputOf(task)).follow(sink, Number(query.get('after')));

  const said = await recorded(nameOf(path, query));
  if (said?.stream === undefined) {
    noteMissing(`stream ${nameOf(path, query)}`);
    sink.begin(404);
  } else {
    sink.begin(200);
    if (said.stream) sink.text(said.stream);
    if (!said.ended) return () => {};
  }
  sink.end();
  return () => {};
}
