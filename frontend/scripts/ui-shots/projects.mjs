// The demo as if its work were divided into projects.
import { CHAT, ROUTINE, TASK } from './ids.mjs';

const WEB = 'p1';
const SYNC = 'p2';
const PROJECTS = [
  { id: '', name: 'General', goal: '' },
  { id: WEB, name: 'Website', goal: 'The page shows how long agents worked on a day, in a week and in a month, and nobody needs the command line to read them.' },
  { id: SYNC, name: 'Two computers', goal: '' },
  { id: 'p4', name: 'Costs', goal: 'Each team sees the hours of its agents at the end of the month.' },
  { id: 'p3', name: 'First release', goal: '', closed: '2026-01-10T10:00:00Z' },
];
const OF = {
  [TASK.signInPage]: WEB, [TASK.month]: WEB, [TASK.running]: WEB, [TASK.csv]: WEB, [TASK.signOut]: SYNC, [TASK.importing]: SYNC, [ROUTINE.links]: WEB,
  [CHAT.polling]: SYNC, [CHAT.asked]: WEB,
};
const placed = (it) => ({ ...it, ...(OF[it.id] && { project: OF[it.id] }) });
const node = (n) => ({ ...n, ...(/sync|reports/.test(n.path) && { project: /sync/.test(n.path) ? SYNC : WEB }) });
const placedSpecs = (tree) => ({ ...tree, nodes: tree.nodes.map(node), groups: tree.groups.map((g) => ({ ...g, nodes: g.nodes.map(node) })) });

/**
 * Changes the events of the streams in changes on their way. The number of its stream is in front
 * of each message, and the list of many tasks comes in several. A text is all that a stream says
 * of which the server knows nothing.
 */
export const withEvents = (changes) => (page) => page.routeWebSocket('**/api/live*', (socket) => {
  const server = socket.connectToServer();
  const streams = new Map();
  const begun = new Map(); // the event that has not ended yet, by the number of its stream
  socket.onMessage((message) => {
    const { open, path } = JSON.parse(message);
    streams.set(open, Object.keys(changes).find((end) => path?.endsWith(end)));
    const text = open !== undefined && changes[streams.get(open)];
    if (typeof text !== 'string') { server.send(message); return; }
    const number = Buffer.alloc(4);
    number.writeUInt32BE(open);
    socket.send(Buffer.concat([number, Buffer.from(text)]));
  });
  server.onMessage((message) => {
    const number = typeof message === 'string' ? undefined : message.readUInt32BE(0);
    const change = number !== undefined && changes[streams.get(number)];
    if (!change) { socket.send(message); return; }
    const all = Buffer.concat([begun.get(number) ?? Buffer.alloc(0), message.subarray(4)]);
    const last = all.lastIndexOf('\n\n');
    const ended = last < 0 ? 0 : last + 2;
    begun.set(number, all.subarray(ended));
    if (!ended) return;
    const text = all.toString('utf8', 0, ended).replace(/event: (\S+)\ndata: (.*)\n\n/g, (whole, name, data) => {
      return change[name] ? `event: ${name}\ndata: ${JSON.stringify(change[name](JSON.parse(data)))}\n\n` : whole;
    });
    socket.send(Buffer.concat([message.subarray(0, 4), Buffer.from(text)]));
  });
});

/** Has the server answer as if the workspace had projects, one of which is on the screen. */
export const inProjects = (view = '*') => async (page) => {
  await withEvents({
    '/tasks/stream': { projects: () => PROJECTS, snapshot: (tasks) => tasks.map(placed), 'task-updated': placed },
    '/specs/stream': { snapshot: placedSpecs },
  })(page);
  const answers = (address, change) => page.route(address, async (route) => {
    const answer = await route.fetch();
    await route.fulfill({ response: answer, json: change(await answer.json()) });
  });
  await answers('**/api/o/**/tasks', (tasks) => (Array.isArray(tasks) ? tasks.map(placed) : tasks));
  await answers('**/api/o/**/agent/sessions?*', (it) => ({ ...it, threads: it.threads.map(placed) }));
  await answers('**/api/o/**/notes', (it) => ({ ...it, notes: it.notes.map((note, i) => ({ ...note, ...(i % 2 && { project: WEB }) })) }));
  await answers('**/api/o/**/specs/tree', placedSpecs);
  // The choice is kept for each workspace, whose ID is not known here.
  await page.addInitScript((chosen) => {
    const { getItem } = Storage.prototype;
    Storage.prototype.getItem = function get(key) { return key.startsWith('wallfacer-project:') ? getItem.call(this, key) ?? chosen : getItem.call(this, key); };
  }, view);
};
export { WEB };
export const EMPTY = 'p4';
