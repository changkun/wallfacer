// The pages of a team server, which the demo does not run: the console believes that it is on one,
// and everything that it asks is answered here. Ada owns Acme.
const DAY = 86_400_000;
const ago = (hours) => new Date(Date.now() - hours * 3_600_000).toISOString();

const ME = {
  id: 'ada', name: 'Ada Lovelace', email: 'ada@acme.example', open: 'acme',
  organizations: [{ slug: 'acme', name: 'Acme', role: 'owner' }, { slug: 'chess', name: 'Chess club', role: 'member' }],
};
const SIGN_IN = [{ id: 'google', name: 'Google' }, { id: 'github', name: 'GitHub' }];
const APP = { id: 'app', name: 'agentlog', owner: 'bo', repositories: ['github.com/acme/agentlog'] };

const boardTask = (id, title, status, more = {}) => ({
  id, title, reporter: 'bo', owner: '', carried: '', asked: '', asked_by: '', project: '', tags: [], needs: [], status, since: ago(3),
  needs_person: false, pulls: [], position: 0, version: 1, changed_by: 'bo', messages: 0, last_by: '', has_work: false, ...more,
});
const BOARD = {
  you: 'ada', whole: true, revision: 1, notes_at: 0, projects: [], board: APP,
  people: [{ id: 'ada', name: 'Ada Lovelace', sees: true }, { id: 'bo', name: 'Bo Diaz', sees: true }, { id: 'chen', name: 'Chen Li', sees: true }],
  rights: {
    work: ['owner'], take: ['lead', 'holder'], answer: ['asked', 'asker'], withdraw: ['reporter', 'lead', 'holder'],
    unshare: ['author', 'lead', 'holder'], project: ['lead', 'holder'], board: ['holder'],
  },
  tasks: [
    boardTask('t1', 'Round each line of the export', 'backlog', { position: 1, asked: 'ada', asked_by: 'bo', tags: ['reports'] }),
    boardTask('t2', 'Entries from the log of an agent', 'backlog', { position: 2, needs: ['t3'] }),
    boardTask('t3', 'Sign in with a second account', 'in_progress', { owner: 'bo', tags: ['cli'], since: ago(1) }),
    boardTask('t4', 'Totals of a month', 'waiting', { owner: 'ada', needs_person: true, pulls: ['https://github.com/acme/agentlog/pull/12'], since: ago(26) }),
    boardTask('t5', 'Names of the weekdays', 'done', { owner: 'chen', since: ago(49) }),
  ],
};
const shown = (id, title, status, hours, more = {}) => ({ id, title, status, needs_person: false, since: ago(hours), pulls: [], remarks: [], ...more });
const SHOWN = {
  workspaces: [
    { id: 'w1', name: 'agentlog', person: 'ada', tasks: [
      shown('s1', 'Sign out and forget the token', 'in_progress', 1), shown('s2', 'Export the week as CSV', 'waiting', 5, { needs_person: true }),
      shown('s3', 'Round the hours to a quarter', 'done', 30, { pulls: ['https://github.com/acme/agentlog/pull/9'] }),
    ] },
    { id: 'w2', name: 'Bank', person: 'bo', tasks: [
      shown('s4', 'Read a statement from a file', 'backlog', 9), shown('s5', 'Retry a payment', 'failed', 7, { needs_person: true }),
    ] },
  ],
  people: [{ id: 'ada', name: 'Ada Lovelace', connected: true }, { id: 'bo', name: 'Bo Diaz', connected: true }, { id: 'chen', name: 'Chen Li', connected: false }],
};
const NOBODY = { workspaces: [], people: [] };
const month = (back) => new Date(Date.now() - back * 30 * DAY).toISOString().slice(0, 7);
const computer = (id, name, person, more = {}) => ({ id, name, person, version: '0.9.0', current: true, seen: ago(0.2), ...more });

const ANSWERS = {
  '/api/debug/health': {},
  '/api/me/profile': ME,
  '/api/signin': SIGN_IN,
  '/api/me/identities': [
    { id: 'g', service: 'Google', email: 'ada@acme.example', added: ago(700) }, { id: 'h', service: 'GitHub', name: 'ada-l', added: ago(200) },
  ],
  '/api/me/computers': [
    { id: 'c1', name: 'studio', organization: 'Acme', created: ago(700), seen: ago(0.2) }, { id: 'c2', name: 'ada-laptop', organization: 'Chess club', created: ago(90), seen: ago(50) },
  ],
  '/api/o/acme/boards': { boards: [APP] },
  '/api/o/acme/members': [
    { id: 'ada', name: 'Ada Lovelace', email: 'ada@acme.example', role: 'owner', since: ago(900) }, { id: 'bo', name: 'Bo Diaz', email: 'bo@acme.example', role: 'member', since: ago(700) },
    { id: 'chen', name: 'Chen Li', role: 'member', since: ago(90) },
  ],
  '/api/o/acme/invitations': [{ id: 'i1', organization: 'Acme', by: 'Ada Lovelace', created: ago(20), ends: ago(-148) }],
  '/api/o/acme/shipping': { shipping: { land: 'pull', check: 'make check', release: 'none', command: '' } },
  '/api/o/acme/rules': {
    number: 4,
    rules: {
      repositories: ['github.com/acme/*'], except: ['github.com/acme/playground'], land: 'pull', review: 'agent', look_at: ['migrations/'], accounts: ['claude'],
      owners_release: true, recorded: false, firm: [], spending_hidden: false,
    },
    computers: [computer('c1', 'studio', 'Ada Lovelace'), computer('c3', 'bo-desk', 'Bo Diaz', { current: false, seen: ago(30) })],
  },
  '/api/o/acme/spending': {
    month: month(0),
    members: [
      { id: 'ada', name: 'Ada Lovelace', months: [{ month: month(0), usd: 42.1, tokens: 3_400_000, unpriced: 200_000 }] },
      { id: 'bo', name: 'Bo Diaz', months: [{ month: month(0), usd: 205, tokens: 9_100_000, unpriced: 0 }] },
    ],
  },
  '/api/connect/BCDF-GHJK': { name: 'studio' },
  '/api/invitations/secret': { id: 'i1', organization: 'Acme', by: 'Bo Diaz', created: ago(20), ends: ago(-148) },
};
const events = (...of) => of.map(([name, data]) => `event: ${name}\ndata: ${JSON.stringify(data)}\n\n`).join('');

/** The console as a server shows it. More answers other than these, by the path. null is for whoever is not signed in. */
export const onServer = (more = {}, team = SHOWN) => async (page) => {
  const answers = { ...ANSWERS, ...more };
  const streams = {
    '/api/o/acme/boards/app/live': events(['board', BOARD]),
    '/api/o/acme/board': events(...team.workspaces.map((w) => ['workspace', w]), ['people', team.people]),
  };
  // Whatever the page says of itself, before its own scripts run.
  await page.addInitScript(() => Object.defineProperty(window, '__WALLFACER__', { get: () => ({ server: true, version: '0.9.0' }), set: () => {} }));
  await page.route((url) => url.pathname.startsWith('/api/'), (route) => {
    const answer = answers[new URL(route.request().url()).pathname];
    return answer ? route.fulfill({ json: answer }) : route.fulfill({ status: answer === null ? 401 : 404, json: { error: 'Not signed in.', code: 'signed_out' } });
  });
  await page.routeWebSocket('**/api/live*', (socket) => socket.onMessage((message) => {
    const { open, path } = JSON.parse(message);
    if (!open) return;
    socket.send(JSON.stringify({ stream: open, status: streams[path] ? 200 : 404 }));
    const number = Buffer.alloc(4);
    number.writeUInt32BE(open);
    if (streams[path]) socket.send(Buffer.concat([number, Buffer.from(streams[path])]));
  }));
};
export const signedOut = onServer({ '/api/me/profile': null });
export const inNone = onServer({ '/api/me/profile': { ...ME, open: '', organizations: [] } });
export const withoutBoards = onServer({ '/api/o/acme/boards': { boards: [] } }, NOBODY);
