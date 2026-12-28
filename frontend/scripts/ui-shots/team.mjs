// The demo as if its workspace showed the board of a team, on which the notes are shared.
const TEAM = {
  state: 'here',
  view: {
    you: 'ada', whole: true, revision: 4, notes_at: 4, projects: [], tasks: [],
    rights: {
      work: ['owner'], take: ['lead', 'holder'], answer: ['asked', 'asker'], withdraw: ['reporter', 'lead', 'holder'],
      unshare: ['author', 'lead', 'holder'], project: ['lead', 'holder'], board: ['holder'],
    },
    board: { id: 'app', name: 'Timesheet', owner: 'ada', repositories: ['github.com/acme/timesheet'] },
    people: [{ id: 'ada', name: 'Ada', sees: true }, { id: 'bo', name: 'Bo', sees: true }],
  },
};
const SHARED = { board: 'app', id: 'n1', version: 2, sum: '' };

/** Shares the notes, by another person when from is their ID. */
export const inTeam = (shared) => async (page) => {
  await page.routeWebSocket('**/api/live*', (socket) => {
    const server = socket.connectToServer();
    const tasks = new Set();
    socket.onMessage((message) => {
      const { open, path } = JSON.parse(message);
      if (path?.endsWith('/tasks/stream')) tasks.add(open);
      server.send(message);
    });
    server.onMessage((message) => {
      socket.send(message);
      // The number of the stream is in front of each piece.
      if (typeof message === 'string' || !tasks.delete(message.readUInt32BE(0))) return;
      socket.send(Buffer.concat([message.subarray(0, 4), Buffer.from(`event: team\ndata: ${JSON.stringify(TEAM)}\n\n`)]));
    });
  });
  const change = (address, to) => page.route(address, async (route) => {
    const answer = await route.fetch();
    await route.fulfill({ response: answer, json: to(await answer.json()) });
  });
  const own = { proposals: [], write_up: { state: '' }, transcript: false, event: undefined, sound: undefined };
  const share = (note) => ({ ...note, ...(shared && { shared: { ...SHARED, ...shared }, sent: true }), ...(shared?.from && note.write_up && own) });
  await change('**/api/o/**/notes', (it) => ({ ...it, notes: it.notes.map((note, i) => (i % 2 ? note : share(note))) }));
  await change('**/api/o/**/notes/*', share);
};
