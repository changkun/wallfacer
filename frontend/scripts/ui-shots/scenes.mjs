// The screens of the console: where each one is, what is set up before it is
// opened (before), and what brings it up (open). The pictures (snap.mjs) and
// the checks (checks.mjs) use the same list. Controls are found by the names a
// person sees.
import { CHAT, MAIL, TASK } from './ids.mjs';
import { issuesOf, noTracker, sourcesAre } from './issues.mjs';
import { addressDown, allIsWell, errorsInProduction } from './production.mjs';
import { muchWaits, nothingWaits } from './inbox.mjs';
import { inTheLanguage, LANGUAGE } from './language.mjs';
import { alone, inTwo, joining } from './organizations.mjs';
import { onProject, PROJECT } from './project.mjs';
import { EMPTY, WEB, inProjects, withEvents } from './projects.mjs';
import { REVIEW, isRead, toReview, wasRead } from './review.mjs';
import { allReleased, fourRepositories, isAlone, isTalkedAbout, mainFails, neverReleased, notSetUp, onItsWay, releaseFailed, releaseHeld, undecided, withoutGitHub } from './shipping.mjs';
import { inNone, onServer, signedOut, withoutBoards } from './server.mjs';
import { inTeam } from './team.mjs';

/** The conversation of the first project, and its other chats. */
const CHATS = '/chat?view=history';

const button = (page, name, options = {}) => page.getByRole('button', { name, exact: typeof name === 'string', ...options });
/** A task that is open, over its page or beside it. */
const openTask = (page) => page.locator('.open-task');
const press = (name) => (page) => button(page, name).first().click();
/** Opens a row that folds what belongs to it. A space can stand before the beginning of its text. */
const opened = (name) => (page) => page.locator('summary').filter({ hasText: new RegExp(name.source.replace(/^\^/, '^\\s*')) }).first().click();
/** The line of an open task that counts what has passed and what is proven. */
const proven = opened(/^\d+ [a-z]/);
/** For a button that a narrow screen does without. */
const pressIfShown = (name) => async (page) => { if (await button(page, name).first().isVisible()) await press(name)(page); };
/** Opens a part of the board that is closed at first on a phone. In a wide window a press would fold it. */
const inColumn = (name) => async (page) => {
  const head = button(page, new RegExp(`^${name}`)).first();
  await head.waitFor();
  if (await head.getAttribute('aria-expanded') === 'false') await head.click();
};
/** Does something with a task, from the menu of its card. On a phone a card has none, and the open task has all of it. */
const ofTask = (name, command) => async (page) => {
  if (page.viewportSize().width > 768) return steps(press(`More for “${name}”`), item(command))(page);
  await page.getByRole('link', { name }).first().click();
  const [itself, others] = [command, /^More/].map((one) => button(page.getByRole('banner'), one).first());
  await itself.or(others).first().waitFor();
  if (await itself.isVisible()) return itself.click();
  await others.click();
  await item(command)(page);
};
const chooseIn = (list, name) => async (page) => {
  await page.getByLabel(list, { exact: true }).last().click();
  await page.getByRole('option', { name }).click();
};
const item = (name) => (page) => page.getByRole('menuitem', { name }).click();
/** On the map, a part begins with what it is and has its name in quotes. */
const node = (kind, inChinese, name = '') => (page) => page.locator('svg').getByRole('button', { name: new RegExp(`^(${kind} |${inChinese})“${name}`) }).first().click();
const choose = (name) => (page) => page.getByRole('combobox', { name }).click();
const keys = (...all) => async (page) => { for (const k of all) await page.keyboard.press(k); };
/** How the board is shown, as the person has chosen it in this browser. */
const shownAs = (view, on = 'board') => (page) => page.addInitScript(([key, v]) => localStorage.setItem(key, v), [`wallfacer-display:${on}`, JSON.stringify(view)]);
const steps = (...all) => async (page) => { for (const s of all) await s(page); };
/** The field of the chat and that of the open task end at the same height. */
async function fieldsInLine(page) {
  if (page.viewportSize().width < 1100) return; // the panel lies over the chat
  const ends = await Promise.all(['.talk__write', '.open-task__foot'].map(async (part) => {
    const field = page.locator(`${part} .files-field`).filter({ visible: true }).first();
    await field.waitFor();
    return field.evaluate((el) => Math.round(el.getBoundingClientRect().bottom));
  }));
  if (ends[0] !== ends[1]) throw new Error(`the fields of the chat and the task end at ${ends.join(' and ')}px`);
}
/** Somebody has signed in. */
const signedIn = async (page) => {
  await answers('**/api/config', { auth_enabled: true })(page);
  await page.route('**/api/me', (route) => route.fulfill({ json: {
    sub: 'changkun', email: MAIL, name: 'Changkun Ou', avatar_url: '', initials: 'CO',
  } }));
};
/** Folds the rail, in which every mark stays where it was. */
async function foldInPlace(page) {
  const marks = () => page.locator('.app-rail :is(.mark-tile, .nav-ico > svg, .running__glyph, .account-mark, .account-person)').evaluateAll((all) => all.map((el) => {
    const { x, y, width } = el.getBoundingClientRect();
    return { name: el.closest('a, button').textContent.trim(), at: `${Math.round(x + width / 2)}, ${Math.round(y)}` };
  }));
  // The page may still be coming up.
  let before = await marks();
  for (let last; JSON.stringify(last) !== JSON.stringify(before);) {
    last = before;
    await page.waitForTimeout(100);
    before = await marks();
  }
  await press('Collapse navigation')(page);
  await button(page, 'Expand navigation').waitFor();
  const now = await marks();
  const moved = before.findIndex(({ at }, i) => at !== now[i]?.at);
  if (moved >= 0) throw new Error(`folding the rail moves ${before[moved].name} from ${before[moved].at} to ${now[moved]?.at}`);
}
/** Presses a tool of the bar, which a tight bar has in its menu under the same name or another. */
const tool = (name, inMenu = name) => async (page) => {
  if (page.viewportSize().width > 600) return press(name)(page);
  await press('More actions')(page);
  await page.locator('[role^="menuitem"]').filter({ hasText: inMenu }).first().click();
};
/** Looks for something in the bar, where a tight one has the field behind an icon. */
const look = (name, words) => async (page) => {
  const field = page.getByRole('textbox', { name });
  if (!await field.isVisible()) await press(name)(page);
  await field.fill(words);
};
/** Adds something to a field, which has one button for all of it at the foot of a phone. */
const adds = (name) => (page) => press(page.viewportSize().width <= 600 ? 'Add' : name)(page);
/** Opens what else can be done with what the page shows. */
const more = (name) => (page) => press(page.viewportSize().width > 600 ? name : 'More actions')(page);

/** A command for the open drawing. */
const ofDrawing = (name) => async (page) => {
  await more('More for “How the parts talk”')(page);
  await page.locator('[role^="menuitem"]').filter({ hasText: name }).first().click();
};

/** Runs a routine, of which a notice tells. The chat window can lie over its button. */
const notice = async (page) => {
  await button(page, 'More for “Check the links of the docs”').dispatchEvent('click');
  await item('Run')(page);
  await page.locator('[data-toast]').waitFor();
};

const search = keys('ControlOrMeta+k');
/** Chooses what is searched. A phone offers it once there is something to look for. */
const ofType = (name, words) => async (page) => {
  const type = page.getByRole('radio', { name });
  if (page.viewportSize().width <= 600) await page.keyboard.type(words);
  await type.click();
};
const write = (text) => (page) => page.getByRole('textbox', { name: 'Message', exact: true }).fill(text);

/** That of the form: the board behind it has a filter of the same name. */
const chooseAssignee = (page) => page.getByRole('dialog').getByRole('combobox', { name: 'Assignee' }).click();
const describe = (text) => (page) => page.getByRole('textbox', { name: 'Task', exact: true }).fill(text);
/** A task with everything that a task can have. */
const writeTask = async (page) => {
  const add = (name) => steps(press('Insert'), item(name))(page);
  await describe('The export leaves out the last day of the month.\n\n- [ ] Look at the time zone first\n- [ ] Compare with `report.go`, which has it right')(page);
  await add('Tags');
  await page.keyboard.type('export, priority:high');
  await page.keyboard.press('Escape');
  await add('Blocked by');
  await page.getByRole('option').first().click();
  await page.keyboard.press('Escape');
  await add('Budget');
  await page.getByLabel('Time, in minutes').fill('45');
  await page.getByLabel('Cost, in US dollars').fill('5');
  await page.keyboard.press('Escape');
  await add('Requirements');
  await page.keyboard.type('The last day of each month is in the file\nThe totals agree with the report');
};

// Files are chosen, not typed. The picture is one of the page itself.
const attach = async (page) => {
  await page.getByLabel('Files to add').last().setInputFiles([
    { name: 'the week as it should be.png', mimeType: 'image/png', buffer: await page.screenshot() },
    { name: 'export.log', mimeType: 'text/plain', buffer: Buffer.from('12:04 wrote 41 lines\n') },
  ]);
  await button(page, 'Remove export.log').waitFor();
};

/** Every file that is read is a picture: a sign that the browser has drawn before. */
const asPicture = async (page) => {
  await page.setContent('<body style="margin:0;display:grid;place-items:center;width:390px;height:300px;background:#dfe7f2;font:600 76px sans-serif">agentlog</body>');
  const body = await page.screenshot({ clip: { x: 0, y: 0, width: 390, height: 300 } });
  await page.route('**/explorer/file?*', (route) => route.fulfill({ body, headers: { 'Content-Type': 'image/png', 'X-File-Binary': 'true' } }));
};

/** The menu of a project in the sidebar is there while its row is pointed at. */
const rowMenu = (name) => async (page) => {
  await page.locator('.nav-row').filter({ hasText: name }).hover();
  await press(`More for “${name}”`)(page);
};
// In a narrow window it is over the columns.
const openProjects = (page) => page.locator('.project-menu:visible').click();
// The server says that the agent is at work in this chat, and the answer never
// comes. So what is sent waits.
const answering = async (page) => {
  const sent = [];
  await page.route('**/agent/sessions?*', async (route) => {
    const answer = await route.fetch();
    const list = await answer.json();
    const threads = list.threads.map((t) => ({ ...t, waiting: sent.filter((m) => m.thread === t.id) }));
    await route.fulfill({ response: answer, json: { ...list, threads, busy_thread_id: CHAT.asked } });
  });
  await page.route('**/agent/messages', (route) => {
    const { thread, message: text } = route.request().postDataJSON();
    sent.push({ id: `m${sent.length}`, thread, text, sent: new Date().toISOString() });
    return route.fulfill({ status: 202, json: { status: 'waits' } });
  });
  // Nothing comes over the connection of the page for it.
  await page.routeWebSocket('**/api/live*', (socket) => {
    const server = socket.connectToServer();
    socket.onMessage((message) => { if (!message.includes('/agent/messages/stream')) server.send(message); });
  });
};

// The server says this in place of what the demo has.
const answers = (address, what) => (page) => page.route(address, async (route) => {
  const answer = await route.fetch();
  await route.fulfill({ response: answer, json: { ...await answer.json(), ...what } });
});

/** There are more chats that belong to no project than the sidebar lists. In one the agent answers. */
const manyChats = async (page) => {
  const names = ['Why the build of the docs takes four minutes on the small computer', 'Names of the commands', 'A page for the week', 'Export for finance', 'Tests that fail at night', 'What the first release needs'];
  await page.route('**/agent/sessions?*', async (route) => {
    const answer = await route.fetch();
    const list = await answer.json();
    const [first] = list.threads;
    const others = names.map((name, i) => ({ ...first, id: `${CHAT.polling.slice(0, -1)}${i + 2}`, name, updated: new Date(Date.now() - (i + 1) * 5 * 60_000).toISOString() }));
    await route.fulfill({ response: answer, json: { ...list, threads: [...list.threads, ...others], busy_thread_id: others[1].id } });
  });
};
/** The names of the chats are longer than the window of a chat is wide. */
const longNames = (page) => page.route('**/agent/sessions?*', async (route) => {
  const answer = await route.fetch();
  const list = await answer.json();
  await route.fulfill({ response: answer, json: { ...list, threads: list.threads.map((thread) => ({ ...thread, name: `${thread.name}, and what the page says to the person until the token is there` })) } });
});
/** A task that was made in a chat waits for the person. */
const fromChat = (page) => changed({ [TASK.csv]: () => ({ from_chat: { chat: CHAT.polling } }) })(page);
/** Scrolls the sidebar to its end and folds it there. */
const foldAtEnd = async (page) => {
  await page.locator('.rail-nav').evaluate((nav) => { nav.scrollTop = nav.scrollHeight; });
  await foldInPlace(page);
};
/** Begins a chat, in which one can write at once. */
const newChat = async (page) => {
  await press('New chat')(page);
  await page.locator('.composer [role="textbox"]:focus, .composer textarea:focus').waitFor();
};

/** Two chats are in the archive. */
/** An answer that asks for one change of each kind: some were done, and some are not possible. */
const boardChanges = (page) => page.route('**/agent/messages?*', async (route) => {
  const [question] = await (await route.fetch()).json();
  const [csv, week] = [{ task: TASK.csv, title: 'Export the hours as CSV' }, { task: TASK.month, title: 'Report of the month' }];
  const changes = [
    { kind: 'task', title: 'Round the hours of each project', text: 'Round to a quarter of an hour, as `agentlog week` does.', after: [csv] },
    { kind: 'message', ...csv, text: 'Leave out entries that are still running, because their hours are not known yet.' },
    { kind: 'after', ...week, after: [csv] }, { kind: 'first', ...week }, { kind: 'start', ...week, state: 'done' }, { kind: 'stop', ...week, state: 'done' }, { kind: 'cancel', ...week },
    { kind: 'start', task: '', state: 'refused', why: 'There is no task 1a2b3c4d in this project.' }, { kind: 'unread', text: 'merge 1a2b3c4d', state: 'refused', why: '“merge 1a2b3c4d” is none of start, message, after, first, stop and cancel.' },
  ].map((change, i) => ({ id: `c${i}`, line: 2, lines: 3, ...change }));
  const content = 'The export comes first, because the report of the month reads its file.\n\n```board\n…\n```\n\nThe rest can wait until it is merged.';
  await route.fulfill({ json: [question, { role: 'assistant', content, changes, timestamp: question.timestamp }] });
});
/** An answer that nobody asked for, below the tasks that it is about. */
const taskNews = (page) => page.route('**/agent/messages?*', async (route) => {
  const all = await (await route.fetch()).json();
  const { timestamp } = all.at(-1);
  const news = [
    { task: TASK.csv, title: 'Export the hours as CSV', state: 'waits' }, { task: TASK.month, title: 'Report of the month', state: 'failed' },
    { task: TASK.signIn, title: 'Refuse an entry that ends before it begins', state: 'landed' },
  ];
  const content = 'The export asks whether entries that are still running belong into the file. I recommend to leave them out, because their hours are not known yet.\n\nThe report failed at its tests; a retry is enough.';
  await route.fulfill({ json: [...all, { role: 'system', content: 'news', news, timestamp }, { role: 'assistant', content, timestamp }] });
});
const archived = async (page) => {
  await page.route('**/agent/sessions?*', async (route) => {
    const answer = await route.fetch();
    const list = await answer.json();
    await route.fulfill({ response: answer, json: { ...list, threads: list.threads.map((t) => ({ ...t, archived: [CHAT.asked, CHAT.failed].includes(t.id) })) } });
  });
};

/** The accounts for models with nothing saved: with whom the programs are signed in, and what the last tests have found. */
const accounts = (claude, openai, checked = {}) => async (page) => {
  await answers('**/api/env', { oauth_token: '', api_key: '', openai_api_key: '' })(page);
  for (const [account, is] of Object.entries({ claude, openai })) await answers(`**/api/auth/${account}/status`, { by: 'none', signed_in: false, email: '', plan: '', ...is })(page);
  await page.route('**/api/config', async (route) => {
    const answer = await route.fetch();
    const config = await answer.json();
    const at = new Date(Date.now() - 4 * 60_000).toISOString();
    const models = config.models.map((m) => {
      const ready = m.account !== 'openai' || !!openai;
      return { ...m, ready, programs: m.programs.map((p, i) => ({ ...p, ready: ready && !i })), missing: undefined, install: undefined, checked: checked[m.account] && { at, ...checked[m.account] } };
    });
    await route.fulfill({ response: answer, json: { ...config, models } });
  });
};
const SIGNED_IN = { by: 'sign_in', signed_in: true };
const PERSON = { ...SIGNED_IN, email: MAIL, plan: 'max' };

// Another device, and the three ways to this computer. The code is not one of the server.
/** What the working copies of all tasks take. */
const storage = (bytes, tasks) => answers('**/api/storage', { bytes, tasks });
const devices = (connected) => async (page) => {
  await answers('**/api/devices', { devices: connected, ways: [
    { by: 'name', address: 'http://studio.local:8080', encrypted: false },
    { by: 'network', address: 'http://192.168.1.20:8080', encrypted: false },
    { by: 'tailscale', address: 'http://100.101.102.103:8080', encrypted: true },
  ] })(page);
  await answers('**/api/devices/code', { code: 'ABCDEFGH' })(page);
};

// The calendars of somebody on a Mac: one that is read, one that macOS has to be asked
// about again, and an account at Google in which nobody has allowed changes yet.
const CALENDARS = {
  mac: true,
  google: { client_id: '1234-agentlog.apps.googleusercontent.com', has_secret: true },
  connecting: { kind: 'google', page: 'https://accounts.google.com/o/oauth2/v2/auth' },
  accounts: [
    { id: 'a1', kind: 'address', name: 'Team', of: 'calendar.google.com', read_at: new Date(Date.now() - 3 * 60_000).toISOString(), calendars: [{ id: 'a1/1', name: 'Team', account: 'Team' }] },
    {
      id: 'a2', kind: 'mac', name: 'Apple Calendar', read_at: new Date(Date.now() - 26 * 3_600_000).toISOString(),
      problem: { account: 'a2', name: 'Apple Calendar', code: 'not_permitted', since: new Date(Date.now() - 25 * 3_600_000).toISOString() },
      calendars: [{ id: 'a2/1', name: 'Family', account: 'iCloud' }, { id: 'a2/2', name: 'Work', account: 'Exchange' }, { id: 'a2/3', name: 'Birthdays', account: 'Other', hidden: true }],
    },
    {
      id: 'a3', kind: 'google', name: MAIL, of: MAIL, read_at: new Date(Date.now() - 3 * 60_000).toISOString(),
      calendars: [{ id: 'a3/1', name: MAIL, account: MAIL, only_read: true }],
    },
  ],
};

// A calendar at Google into which events can be put: one of a series there, and one with
// another person in it.
const withGoogle = async (page) => {
  const day = (days, hour) => new Date(new Date(Date.now() + days * 86_400_000).setHours(hour, 0, 0, 0)).toISOString();
  const calendar = { id: 'a3/1', name: MAIL, account: MAIL, color: '#0b8043', writable: true };
  const one = { calendar: calendar.id, uid: 'yoga', title: 'Yoga', place: 'Studio on Mill Road', start: day(1, 18), end: day(1, 19) };
  const events = [
    { ...one, id: 'yoga_1', occurrence: day(1, 18), link: 'https://www.google.com/calendar/event?eid=1' },
    {
      ...one, uid: 'hours', title: 'What counts as an hour', place: 'Room 4', start: day(1, 11), end: day(1, 12), fixed: 'others', link: 'https://www.google.com/calendar/event?eid=2',
      people: [{ name: 'Jonas', answer: 'accepted' }, { name: 'Changkun', me: true, answer: 'accepted' }],
    },
  ];
  await page.route('**/api/schedule?*', async (route) => {
    const answer = await route.fetch();
    const read = await answer.json();
    await route.fulfill({ response: answer, json: { ...read, calendars: [...read.calendars, calendar], events: [...read.events, ...events] } });
  });
  await page.route('**/api/schedule/events/yoga_1?*', (route) => route.fulfill({ json: { ...one, id: 'yoga_1', occurrence: day(1, 18), version: '1' } }));
};

/** An invitation as companies send them: with everybody, and with a page about how to dial in. */
const invitation = async (page) => {
  await page.route('**/api/schedule?*', async (route) => {
    const answer = await route.fetch();
    const read = await answer.json();
    const at = (hour) => new Date(new Date(Date.now() + 86_400_000).setHours(hour, 0, 0, 0)).toISOString();
    const people = ['Jonas', 'Ines', 'Bo', 'Chen', 'Mr. Okafor', 'Lena', 'Tomás', 'Aylin'].map((name, i) => ({ name, answer: ['accepted', 'declined', 'tentative'][i % 3] }));
    await route.fulfill({ response: answer, json: { ...read, events: [...read.events, {
      calendar: read.calendars[0].id, id: 'hours_1', uid: 'hours', title: 'What counts as an hour', place: 'https://meet.example.com/hours', call: 'https://meet.example.com/hours', start: at(11), end: at(12), people,
      text: 'We decide whether the time counts in which an agent waits for an answer, and what happens to an entry that goes over midnight. Please bring one run as an example.\n\nJoin from a computer: https://meet.example.com/hours\nJoin by telephone: +49 30 5550 1420, code 204 118\nJoin from a meeting room: 204118@meet.example.com\n\nIf the telephone does not take the code, wait for the second tone and enter it again. Whoever is early waits in the lobby until the first person of the team is there.',
    }] } });
  });
};

/** Has the server say that a task has changed, once the page has them all. change gets the task and its folder. */
const changed = (changes) => (page) => page.routeWebSocket('**/api/live*', (socket) => {
  const server = socket.connectToServer();
  let stream;
  socket.onMessage((message) => {
    const { open, path } = JSON.parse(message);
    if (path?.endsWith('/tasks/stream')) stream = { number: open, path: path.replace(/stream$/, '') };
    server.send(message);
  });
  server.onMessage(async (message) => {
    socket.send(message);
    // The first piece is the list. The number of its stream is in front of each.
    if (typeof message === 'string' || message.readUInt32BE(0) !== stream?.number) return;
    const { number, path } = stream;
    stream = undefined;
    for (const [id, change] of Object.entries(changes)) {
      const it = await page.evaluate(async (address) => (await fetch(address, { headers: { Authorization: `Bearer ${window.__WALLFACER__.serverApiKey}` } })).json(), path + id)
        .catch((e) => { if (!page.isClosed()) throw e; });
      if (!it) return; // The stream came back while the page was closing.
      const text = JSON.stringify({ ...it, ...change(Object.keys(it.worktree_paths ?? {})[0]) });
      const head = Buffer.alloc(4);
      head.writeUInt32BE(number);
      socket.send(Buffer.concat([head, Buffer.from(`event: task-updated\ndata: ${text}\n\n`)]));
    }
  });
});

/** Has the server say that the workspace has no task. */
const withoutTasks = withEvents({ '/tasks/stream': { snapshot: () => [] } });

/** Has the server say that the workspace has neither a task nor a spec. */
const withoutWork = async (page) => {
  const without = (tree) => ({ ...tree, groups: tree.groups.map((group) => ({ ...group, nodes: [], progress: {}, index: null })) });
  await withEvents({ '/tasks/stream': { snapshot: () => [] }, '/specs/stream': { snapshot: without } })(page);
  await page.route('**/api/o/**/specs/tree', async (route) => {
    const answer = await route.fetch();
    await route.fulfill({ response: answer, json: without(await answer.json()) });
  });
};

// The app of the demo is that of the task about the page, which start.mjs has started.
const appShows = (page) => page.frameLocator('iframe').getByText('website, for 1 h').waitFor();
/** Has the server say something else about the open workspace, and with it other things that the stream of its tasks tells. */
const opens = (change, more = {}) => async (page) => {
  const changed = async (route) => {
    const answer = await route.fetch();
    await route.fulfill({ response: answer, json: change(await answer.json()) });
  };
  for (const address of ['**/api/o/*/w/*', '**/api/workspaces/*/open']) await page.route(address, changed);
  await withEvents({ '/tasks/stream': { workspace: change, ...more } })(page);
};
// A workspace without a start command.
const unsaid = opens((state) => ({ ...state, workspace: { ...state.workspace, programs: [] } }));
const INSTALL = { run: 'npm ci', within: 'frontend', again: ['frontend/package-lock.json'] };
/** The repository has a lock file, which the project of the demo has not. */
const suggests = (page) => page.route('**/hooks/proposals', async (route) => {
  const state = await (await route.fetch({ url: route.request().url().replace('/hooks/proposals', '') })).json();
  await route.fulfill({ json: { hooks: [{ moment: 'made', folder: state.workspace.folders[0], hook: INSTALL, file: INSTALL.again[0] }] } });
});
/** Has the server say something else about every workspace. */
const workspacesAre = (change) => async (page) => {
  await opens((state) => ({ ...state, workspace: change(state.workspace) }))(page);
  await page.route('**/api/workspaces', async (route) => {
    const answer = await route.fetch();
    const all = await answer.json();
    await route.fulfill({ response: answer, json: { ...all, workspaces: all.workspaces.map(change) } });
  });
};
/** The repository brings its hooks in a file, which has changed since the person allowed it, and a task waits for the answer. */
const FILE = {
  hash: 'f1', state: 'asks', before: { made: [INSTALL], landing: [{ run: 'make lint' }, { run: 'make check' }] },
  hooks: {
    made: [INSTALL], done: [{ run: 'make test', windows: 'go test ./...' }, { ask: 'Check that every new option is in docs/options.md, with an example that works.', changes: true }],
    landing: [{ run: 'make lint' }, { run: 'npm --prefix frontend run test:unit -- --reporter=dot --coverage --coverage.reporter=json-summary', name: 'Unit tests', minutes: 45 }],
  },
};
const bringsHooks = (file) => async (page) => {
  let folder = '';
  await opens((state) => {
    ([folder] = state.workspace.folders);
    return state;
  })(page);
  const holds = (task) => (task.id === TASK.csv ? { ...task, held_hooks: { moment: 'landing', folder } } : task);
  await withEvents({ '/tasks/stream': { snapshot: (tasks) => tasks.map(holds), 'task-updated': holds } })(page);
  // A page that comes to the front asks for its tasks once more.
  await page.route('**/api/o/*/w/*/tasks', async (route) => {
    if (route.request().method() !== 'GET') { await route.fallback(); return; }
    const answer = await route.fetch();
    await route.fulfill({ response: answer, json: (await answer.json()).map(holds) });
  });
  await page.route('**/hooks', (route) => route.fulfill({ json: { files: [{ folder, ...FILE, ...file }] } }));
};
const specsIn = (folder, more = {}) => ({ folder, dir: `/home/ada/.latere/specs/agentlog-1a2b3c4d/${folder || 'specs'}`, kept: 0, ...more });
/** The app has specs of the only repository, which has got others. */
const specsInApp = workspacesAre((w) => ({ ...w, specs_at: { [w.folders[0]]: specsIn('', { kept: 3, found: true }) } }));
/** Three repositories, of which two have their specs elsewhere than the others. */
const specsApart = workspacesAre((w) => {
  const [folder] = w.folders;
  const all = { [folder]: specsIn('specs'), [`${folder}-site`]: specsIn('docs/specs'), [`${folder}-cli`]: specsIn('', { kept: 3 }) };
  return { ...w, folders: Object.keys(all), specs_at: all, specs_of: { [`${folder}-site`]: { folder: 'docs/specs' } } };
});
/** The folder has files that a move of the specs would write over. */
const specsTaken = async (page) => {
  await specsInApp(page);
  await page.route('**/move-specs', (route) => route.fulfill({
    status: 409, json: { error: { code: 'specs_files_taken', message: 'The repository has other files with the same names. Choose another folder, or rename the files.', details: { files: ['specs/core/output.md', 'specs/core/sync.md'] } } },
  }));
};
/** The workspace has two repositories, and what runs in a new working copy, when the agent is done and before work is merged. */
const hooked = (own) => workspacesAre((workspace) => {
  const [folder] = workspace.folders;
  return { ...workspace, folders: [folder, `${folder}-site`], specs_at: { [folder]: specsIn('specs'), [`${folder}-site`]: specsIn('specs') }, hooks: { made: own ? [] : [INSTALL], done: [{ run: 'make test' }, { ask: 'Simplify it.', changes: true, minutes: 10 }], landing: [{ run: 'make lint', name: 'Lint' }, { run: 'npm --prefix frontend run test:unit -- --reporter=dot' }] }, hooks_of: own ? { [folder]: { landing: [{ run: 'make check' }] } } : {} };
});
/** What the workspace runs before work is merged, with this review. */
const reviewedBy = (...review) => workspacesAre((workspace) => ({ ...workspace, hooks: { landing: [{ run: 'make lint', name: 'Lint' }, ...review] } }));
/** The only repository is deployed after each merge, and published with each release. */
const DEPLOY = { run: './scripts/deploy.sh production', name: 'Deploy', variables: '~/.config/agentlog/deploy.env' };
const deploys = workspacesAre((workspace) => ({
  ...workspace, shipping: { land: 'push', release: 'tag', command: '' },
  hooks: { made: [INSTALL], done: [{ run: 'make test' }], landing: [{ run: 'make check' }], landed: [DEPLOY, { ask: 'Update the docs.' }], released: [{ run: 'npm publish' }] },
}));
// The disk is full, so nothing that is ready is accepted by itself.
const rests = opens((state) => ({
  ...state, automation: { ...state.automation, autosubmit: true },
  watcher_health: [{ name: 'auto-submit', healthy: false, failures: 3, last_reason: 'write tasks.json: no space left on device' }],
}));
// The repository is at a host and can be released.
const withSwitches = (state) => ({
  ...state, automation: { ...state.automation, release: 'week' }, automation_rows: [...state.automation_rows, 'repair', 'release'],
});
const everySwitch = opens(withSwitches);
const RULES = { repositories: [], except: [], look_at: [], accounts: [], owners_release: true, recorded: false, firm: [], spending_hidden: false };
/** The organization of the workspace leaves merging and releases to people. */
const heldBack = opens(withSwitches, { rules: () => ({ organization: 'Latere Labs', owner: false, rules: RULES, lands: {}, idle: ['autosubmit', 'release'] }) });
const onGitHub = issuesOf(opens);
// The server says that the app of the task has ended, with what it printed.
const ended = (page) => page.routeWebSocket('**/api/live*', (socket) => {
  const server = socket.connectToServer();
  socket.onMessage((message) => {
    const { open, path } = JSON.parse(message);
    if (!path?.includes('/previews/')) { server.send(message); return; }
    const head = Buffer.alloc(4);
    head.writeUInt32BE(open);
    socket.send(JSON.stringify({ stream: open, status: 200 }));
    socket.send(Buffer.concat([head, Buffer.from("$ make dev\nnode web/dev.mjs\n\nSyntaxError: Unexpected token ')'\n    at web/dev.mjs:14:3\n\nNode.js v24.1.0\nmake: *** [Makefile:8: dev] Error 1\n")]));
    socket.send(JSON.stringify({ stream: open, ended: true }));
  });
  server.onMessage((message) => {
    const text = typeof message === 'string' ? '' : message.toString('utf8', 4);
    if (!text.startsWith('event: previews')) { socket.send(message); return; }
    const states = [{ of: TASK.csv, started_at: now(), programs: [{ name: 'web', phase: 'ended', framed: false, end: 'itself', code: 2 }] }];
    socket.send(Buffer.concat([message.subarray(0, 4), Buffer.from(`event: previews\ndata: ${JSON.stringify(states)}\n\n`)]));
  });
});

/** Gives the note about the week what a recording has left. */
const OUTDATED = {
  candidates: [
    { path: 'specs/api/http.md', title: 'The HTTP API', files: ['api/http.go'] }, { path: 'specs/core/entries-file.md', title: 'The file of the entries', files: ['store/file.go', 'store/lock.go'] },
  ],
};
const CHANGES = { patch: `diff --git a/api/http.go b/api/http.go
--- a/api/http.go
+++ b/api/http.go
@@ -41,7 +41,9 @@ func (s *Server) entries(w http.ResponseWriter, r *http.Request) {
 	entries, err := s.store.Between(from, to)
 	if err != nil {
-		http.Error(w, err.Error(), http.StatusInternalServerError)
+		s.log.Error("read the entries", "error", err)
+		http.Error(w, "The entries could not be read.", http.StatusInternalServerError)
 		return
 	}
+	w.Header().Set("Cache-Control", "no-store")
 	json.NewEncoder(w).Encode(entries)
 }
` };
const withSound = (sound) => answers('**/notes/*-plan-the-week', { sound });
const LONG = { seconds: 2712, since: new Date(Date.now() - 4 * 60_000).toISOString() };
// The sound of a test goes nowhere, so that the note is the same for the next one.
const takesSound = async (page) => {
  await page.route('**/notes/*/sound', async (route) => {
    const { origin, pathname } = new URL(route.request().url());
    const note = await (await route.fetch({ url: origin + pathname.replace(/\/sound$/, ''), method: 'GET', postData: '' })).json();
    await route.fulfill({ status: 201, json: { note, recording: 'r1' } });
  });
  await page.route('**/notes/*/sound/*', (route) => route.fulfill({ status: 204 }));
};
const speaks = answers('**/api/config', { speech: true });
const SPEECH = {
  by: 'program', problem: 'no_model', keep: 'week',
  program: { found: '/opt/homebrew/bin/whisper-cli', path: '', model: '', models: [{ path: '/opt/homebrew/share/whisper.cpp/ggml-small.bin', name: 'small', size: 487_601_967 }] },
};

// Daily backups whose disk is not connected today.
const BACKUPS = {
  folder: '/Volumes/Safe/Wallfacer', daily: true, fault: 'gone', failed_at: new Date(Date.now() - 40 * 60_000).toISOString(),
  last: { file: '/Volumes/Safe/Wallfacer/wallfacer-studio-daily-2026-12-24-090300.zip', at: new Date(Date.now() - 49 * 3_600_000).toISOString(), bytes: 48_211_904, files: 1312 },
};

const now = () => new Date().toISOString();
const inLine = (at) => (folder) => ({ status: 'committing', targets: { [folder]: 'main' }, landing: { accepted_at: now(), in: { [folder]: at } } });
// Two tasks wait for a branch that has gone on here and on the remote.
const standsStill = async (page) => {
  let folder = '';
  await changed({ [TASK.csv]: (f) => { folder = f; return inLine({ place: 1, held: true })(f); }, [TASK.running]: inLine({ place: 2 }) })(page);
  await page.route('**/git/line-questions', (route) => route.fulfill({ json: { questions: [{ folder, branch: 'main', here: 2, remote: 5 }] } }));
};
const didNotLand = changed({
  [TASK.csv]: (folder) => ({ landing: { accepted_at: now(), stop: {
    problem: 'in_the_way', text: 'main in agentlog cannot be updated because of your uncommitted changes in internal/cli/cli.go. Commit or stash them, then select Retry merge.',
    uncommitted: [{ folder, files: ['internal/cli/cli.go'] }],
  } } }),
});
/** An agent has resolved a conflict of work that goes into a pull request, and a person looks at it. */
const resolved = changed({ [TASK.csv]: (folder) => ({ landing: { accepted_at: now(), by_automation: true, in_pull: [folder], stop: {
  problem: 'resolved', text: 'The agent resolved a conflict in agentlog. The agent also changed files without a conflict: `README.md`. Review the changes, then select Update pull request.',
} } }) });
/** A task that its person has started while another one runs. */
const startsNext = changed({ [TASK.signInPage]: () => ({ queued_at: now() }) });
const lands = (page) => page.getByText('is paused:').first().waitFor({ state: 'attached' });

// Two tasks write to each other: one waits for an answer, the other has been asked
// too often without a person.
// The work of a task is done, and the second of its checks runs.
const aRun = (name, outcome) => ({ id: name, name, kind: 'command', moment: 'done', of: name, folder: '', trees: {}, started: now(), ended: outcome && now(), outcome });
const checking = changed({ [TASK.csv]: () => ({ status: 'in_progress', updated_at: now(), hooks: [aRun('go vet ./...', 'passed'), aRun('make test'), aRun('Every command is documented', 'failed')] }) });
const checkStops = changed({ [TASK.csv]: () => ({ hooks: [aRun('make test', 'passed'), { ...aRun('make check', 'failed'), moment: 'landing' }], landing: { accepted_at: now(), stop: {
  problem: 'check', text: '`make check` fails with the work on main of agentlog. The agent tried 3 times.', detail: 'internal/cli/cli.go:41:2: undefined: week',
} } }) });
// The review of a task runs, or has passed it although one of its reviewers has something against it.
const aReview = (more) => ({ ...aRun('Review'), kind: 'review', moment: 'landing', of: 'review', method: 'consensus', ...more });
const underReview = changed({ [TASK.csv]: () => ({ status: 'in_progress', updated_at: now(), hooks: [aRun('make test', 'passed'), aReview({ answers: [{ turn: 3 }, { turn: 4 }, { turn: 5 }] })] }) });
/** The agent of a task has given its work to others, and has changed how it is split since then: one is done, one is reviewed, two wait and one was given up. */
const ago = (minutes) => new Date(Date.now() - minutes * 60_000).toISOString();
const aPart = (name, position, more) => ({
  kind: 'part', id: `part-${position}`, title: name, prompt: '', position, part: { lead: TASK.csv, name }, execution_attempt: 1, session_id: null, result: null, stop_reason: null,
  usage: { input_tokens: 0, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 0 }, created_at: ago(41), updated_at: now(), ...more,
});
const QUOTES = 'part-1';
const PARTS = () => [
  aPart('report-columns', 0, { status: 'done', turns: 2, worked_ms: 374_000 }),
  aPart('quotes-and-line-breaks', 1, {
    status: 'in_progress', turns: 1, started_at: ago(14), session_id: 's', prompt: 'Write each field as RFC 4180 has it: quotes around a field with a comma, a quote or a line break, and two quotes for one.', worktree_paths: { '/agentlog': '/copies/quotes' },
    usage: { input_tokens: 21_400, output_tokens: 3_100, cache_read_input_tokens: 160_000, cache_creation_input_tokens: 9_000, cost_usd: 0.21 }, hooks: [{ ...aRun('Review'), kind: 'review', of: 'review' }],
  }),
  aPart('excel-file', 2, { status: 'cancelled', turns: 1, worked_ms: 95_000 }),
  aPart('separator', 3, { status: 'waiting', turns: 1, worked_ms: 192_000, result: 'Which separator do other countries need?' }),
  aPart('command-and-its-help', 4, { status: 'backlog', turns: 0, depends_on: [QUOTES, 'part-3'] }),
];
/** What the agent of the open part has printed. */
const SAYS = () => [
  { kind: 'turn', turn: 1 },
  { kind: 'assistant', text: 'The writer of the standard library already does this, so csv.go uses it. A field that begins with a space gets quotes as well.', at: Date.parse(ago(6)) },
  { kind: 'tool_start', tool: { id: 'x', name: 'Bash', input: { command: 'go test ./internal/report' } }, at: Date.parse(ago(1)) },
].map((e) => `${JSON.stringify(e)}\n`).join('');
const PLAN = () => [
  { turn: 1, at: ago(41), why: 'The columns are what all of it shares, so they come first.', added: ['report-columns', 'quotes-and-line-breaks', 'excel-file', 'command-and-its-help'] },
  { turn: 2, at: ago(20), why: 'Some countries need a separator of their own, so there is a part for it in place of the Excel file.', added: ['separator'], changed: ['command-and-its-help'], cancelled: ['excel-file'] },
];
const inParts = async (page) => {
  await withEvents({ [`/tasks/${QUOTES}/logs?format=events&after=0`]: SAYS(), '/tasks/stream': {
    parts: PARTS,
    snapshot: (all) => all.map((t) => (t.id === TASK.csv ? { ...t, status: 'waiting', started_at: ago(47), evidence: { nothing: true }, plan: PLAN(), parts: { all: 4, done: 1, going: 1, worked_ms: 90_000, usage: { cost_usd: 0.21 } } } : t)),
  } })(page);
  // The server does not know the parts.
  const answers = { spans: { spans: [] }, 'turn-usage': [], comments: { threads: [] }, oversight: { status: 'pending' }, evidence: { requirements: [] }, pr: { repositories: [], offered: false }, shipping: { ways: [] }, diff: { diff: '', behind_counts: {} }, commits: [] };
  for (const [what, json] of Object.entries(answers)) await page.route(`**/tasks/part-*/${what}*`, (route) => route.fulfill({ json }));
  await page.route('**/tasks/part-*/events*', (route) => route.fulfill({ json: { events: [
    { id: 1, task_id: QUOTES, event_type: 'state_change', data: { to: 'backlog' }, created_at: ago(41) }, { id: 2, task_id: QUOTES, event_type: 'state_change', data: { from: 'backlog', to: 'in_progress' }, created_at: ago(14) },
  ].filter(({ id }) => id > Number(new URL(route.request().url()).searchParams.get('after'))), next_after: 2, has_more: false, total_filtered: 2 } }));
};
const VOTES = [
  { model: 'claude-opus-5-6', outcome: 'passed' }, { model: 'gpt-5-codex', outcome: 'passed' },
  { model: 'claude-sonnet-4-5', outcome: 'failed', faults: [{ file: 'internal/cli/export.go', line: 14, says: 'An error of the disk is not shown, so half a file looks like all of it.' }] },
];
const hasPassed = async (page) => {
  await changed({ [TASK.csv]: () => ({ hooks: [aRun('make test', 'passed'), aReview({ id: 'passed', outcome: 'passed', ended: now(), since: 2, problems: 1, answers: VOTES.map(({ model, outcome }, i) => ({ turn: i + 3, model, outcome })) })] }) })(page);
  await page.route('**/hooks/passed/verdict', (route) => route.fulfill({ json: { outcome: 'passed', votes: VOTES } }));
};
/** The work is merged, and has not come where it should. */
const afterMerging = changed({
  [TASK.signIn]: () => ({ hooks: [{ ...aRun('Deploy', 'failed'), moment: 'landed' }] }),
  [TASK.links]: () => ({ held_hooks: { moment: 'landed', folder: '/agentlog' } }),
});
const from = (task, name) => ({ kind: 'task', task, name });
const [exporter, runs] = [from(TASK.csv, 'Export the week as CSV'), from(TASK.running, 'Show what is running on the page')];
const asks = { id: 'm1', from: exporter, asks: true, aside: true, sent: now(), text: 'Do you still rename `store.Hours`? The export is about to call it.' };
const talking = changed({
  [TASK.csv]: () => ({ asked: [{ id: 'm1', task: TASK.running, name: runs.name, asked: now() }], inbox: [{ ...asks, id: 'm2', from: runs, text: 'Is the entry that is running part of the export?' }], merges: [{ at: now(), commits: { '/agentlog': 'a1b2c3d4e5' } }] }),
  [TASK.running]: () => ({ status: 'waiting', alone: 5, inbox: [asks] }),
});
const letters = async (page) => {
  await talking(page);
  await page.route(`**/tasks/${TASK.csv}/events?after=0&*`, async (route) => {
    const answer = await route.fetch();
    const page = await answer.json();
    const said = [['letter', { ...asks, to: runs }], ['message', { ...asks, id: 'm3', from: runs, asks: false, answers: 'm1', text: 'Yes, it is `store.Entries` now.' }]];
    await route.fulfill({ response: answer, json: { ...page, events: [...page.events, ...said.map(([event_type, data], i) => ({ id: 9000 + i, task_id: TASK.csv, event_type, data, created_at: now() }))] } });
  });
};
/** One waits for the other. A card on a phone has one note, and that of the other task has the place of a letter. */
const hasAsked = (page) => page.getByText(page.viewportSize().width > 768 ? /^Waiting for “/ : 'Paused after 5 turns').first().waitFor({ state: 'attached' });

// Somebody of the organization has asked about a task, and somebody else has seen it.
const remark = (n, min, text, name) => ({ id: `r${n}`, text, sent: new Date(Date.now() - min * 60_000).toISOString(), ...(name && { person: name, name, unread: min < 60 }) });
const saidAboutIt = changed({
  [TASK.csv]: () => ({ remarks: [
    remark(1, 190, 'Which weeks does it export? We need **ISO weeks** for the costs, see `internal/report`.', 'Bo'), remark(2, 150, 'ISO weeks, from Monday.'), remark(3, 12, 'Good. Then please also name the week in the file name.\n\n- `2026-W51.csv`', 'Chen'),
  ] }),
});
const asked = async (page) => {
  await saidAboutIt(page);
  // The server does not know these messages, and would take them off the task.
  await page.route('**/remarks/read', (route) => route.fulfill({ status: 204 }));
};

const openPart = async (page) => { await openTask(page).getByRole('link', { name: /^quotes-and-line-breaks/ }).click(); await page.locator('.open-task[aria-label="quotes-and-line-breaks"]').waitFor(); };
const task = (id, tab) => `/board?task=${id}${tab ? `&tab=${tab}` : ''}`;
const chat = (id) => `/chat?chat=${id}`;
/** One of the files of a change, open. They are closed on a phone. */
async function fileOfDiff(page, path) {
  const file = page.locator('.diff-file', { hasText: path });
  const name = file.locator('button[aria-expanded]').first();
  await name.waitFor();
  if (await name.getAttribute('aria-expanded') === 'false') await name.click();
  return file;
}
/** Writes to the agent about a line that it has changed. */
async function comment(page) {
  const file = await fileOfDiff(page, 'internal/cli/cli.go');
  await file.getByRole('button', { name: 'Comment on line 28' }).last().click();
  await page.getByRole('textbox', { name: 'Comment on line 28' }).fill('`agentlog help` has to name this command too.');
}
const showSource = tool('Source');
/** A narrow window has no tree: a folder is a page there, with what is in it. */
const isNarrow = (page) => page.viewportSize().width <= 900;
const row = (name) => (page) => (isNarrow(page)
  ? page.locator('.entry-row').filter({ has: page.getByText(name, { exact: true }) }).last()
  : page.getByRole('treeitem', { name, exact: true }).first()).click();
/** The page of a commit that wrote several specs. The scenes that save a file put theirs above it. */
const aCommit = steps((page) => page.locator('.changes + .btn').click(), (page) => page.locator('.changes .ship-row').filter({ hasText: 'specs: the sign-in' }).click(), (page) => page.locator('.diff-file').first().waitFor());
const openFile = steps(row('docs'), row('usage.md'));
/** What can be done with a row is in its menu, which is there for the pointer, or in that of its page. */
const inRow = (name, command) => async (page) => {
  if (isNarrow(page)) {
    await row(name)(page);
    await more(`More for “${name}”`)(page);
  } else {
    await page.getByRole('treeitem', { name, exact: true }).first().hover();
    await press(`More for “${name}”`)(page);
  }
  if (command) await item(command)(page);
};
/** Begins a new file in the folder. */
const newIn = (name) => async (page) => {
  await row(name)(page);
  await press('New')(page);
  await page.getByRole('menuitem', { name: 'File', exact: true }).click();
};
/** What else the steps of an open task have. The bar of a phone has a button of the same name. */
const moreOfSteps = (page) => button(openTask(page), 'More').click();
/** Moves everything on the drawing a little. */
const movesAll = async (page) => {
  await page.locator('.excalidraw canvas').last().click({ position: { x: 12, y: 200 } });
  for (const key of ['ControlOrMeta+a', 'ArrowRight']) await page.keyboard.press(key);
};
/** The files that tasks changed last. */
const withTouched = (page) => page.route('**/files/touched', async (route) => {
  const { workspaces: [{ folders: [folder] }] } = await (await page.request.get(new URL('/api/workspaces', route.request().url()).href, { headers: route.request().headers() })).json();
  const by = (id, title, minutes, ...paths) => paths.map((path) => ({ folder, path, at: new Date(Date.now() - minutes * 60_000).toISOString(), task: { id, title } }));
  await route.fulfill({ json: [
    ...by(TASK.csv, 'Export the hours as CSV', 12, 'internal/report/csv.go', 'internal/cli/cli.go', 'docs/usage.md', 'README.md'),
    ...by(TASK.month, 'Report of the month', 190, 'internal/report/report.go'),
  ] });
});
/** Begins a comment on a line: beside it, or from the menu where nothing is beside the lines. */
const commentOnLine = (line) => async (page) => {
  if (!isNarrow(page)) return press(`Comment on line ${line}`)(page);
  await page.locator('.code-editor .cm-line').nth(line - 1).click();
  await more(/^More for/)(page);
  await item('Comment')(page);
};
/** What is written in the open file. Below it can be a field to ask an agent. */
const textOfFile = (page) => page.locator('.code-editor .cm-content:visible');
/** Writes into the open file, and into the same file on disk. */
async function changeBoth(page) {
  await textOfFile(page).click();
  await page.keyboard.type('mine ');
  await page.evaluate(async () => {
    const headers = { Authorization: `Bearer ${window.__WALLFACER__.serverApiKey}` };
    const { workspaces: [{ org, id, folders: [folder] }] } = await (await fetch('/api/workspaces', { headers })).json();
    const address = `/api/o/${org}/w/${id}/explorer/file`;
    const file = { workspace: folder, path: `${folder}/docs/usage.md` };
    const text = await (await fetch(`${address}?${new URLSearchParams(file)}`, { headers })).text();
    await fetch(address, { method: 'PUT', headers, body: JSON.stringify({ ...file, content: `${text}\n${Math.random()}\n` }) });
  });
  await button(page, 'Compare').waitFor();
}
const openNote = (name) => async (page) => {
  await page.getByRole('link', { name }).first().click();
  await page.getByRole('textbox', { name: 'Text', exact: true }).waitFor(); // The note is asked for only now.
};
/** Opens a tab of a note. The words of the tabs, or on a phone the piece they lie on, what is in the open one and the buttons below it begin at one line. */
const noteTab = (name, ...below) => async (page) => {
  await page.getByRole('tab', { name }).click();
  const left = (el) => el.evaluate((e) => {
    const { left: edge } = e.getBoundingClientRect();
    return Math.round(edge + parseFloat(getComputedStyle(e).paddingLeft) + parseFloat(getComputedStyle(e).borderLeftWidth));
  });
  const tabs = page.getByRole('tablist').first();
  const first = await tabs.evaluate((e) => getComputedStyle(e).backgroundColor !== 'rgba(0, 0, 0, 0)' && Math.round(e.getBoundingClientRect().left)) || await left(tabs.getByRole('tab').first());
  for (const text of below) {
    const at = await left(page.getByRole('tabpanel').getByText(text, { exact: true }).first());
    if (at !== first) throw new Error(`“${text}” begins at ${at}, and the tabs over it at ${first}`);
  }
};
/** Has an event start a task. The field for that is at the end of its card, which grows downwards; a sheet at the foot of a phone grows upwards. */
async function startTask(page) {
  const title = page.locator('.event-window').getByRole('heading').first();
  const top = async () => Math.round((await title.boundingBox()).y);
  const before = page.viewportSize().width > 720 && await top();
  await page.getByRole('switch', { name: 'Start task' }).click();
  await page.getByRole('textbox', { name: 'Task' }).waitFor();
  await page.waitForTimeout(200);
  if (before && before !== await top()) throw new Error(`the card of an event moves from ${before} to ${await top()} when its field for a task comes`);
}
/** Tomorrow in the week, which can be the next one. A phone shows one day of it. */
async function toTomorrow(page) {
  const tomorrow = new Date(Date.now() + 86_400_000);
  if (tomorrow.getDay() === 0) await press('Next week')(page);
  const day = tomorrow.toLocaleDateString(LANGUAGE === 'en' ? 'en-US' : LANGUAGE, { weekday: 'long' });
  await pressIfShown(new RegExp(LANGUAGE === 'en' ? `^${day}, ` : day))(page);
}
/** Writes into the open note while its file is changed by somebody else. */
async function changeNote(page) {
  const text = page.getByRole('textbox', { name: 'Text', exact: true });
  await page.evaluate(async () => {
    const headers = { Authorization: `Bearer ${window.__WALLFACER__.serverApiKey}` };
    const { workspaces: [{ org, id }] } = await (await fetch('/api/workspaces', { headers })).json();
    const address = `/api/o/${org}/w/${id}${location.pathname}`;
    const note = await (await fetch(address, { headers })).json();
    await fetch(address, { method: 'PUT', headers, body: JSON.stringify({ title: note.title, text: `${note.text}\n- A price (${Math.random()})`, version: note.version }) });
  });
  await text.pressSequentially('Mine. ');
  await page.getByText('This note was changed elsewhere').waitFor();
}
/** Has the server refuse a text of a task, because a chat about it has written another one. */
const hasOtherText = (page) => page.route(`**/tasks/${TASK.month}`, (route) => (route.request().method() !== 'PATCH' ? route.fallback() : route.fulfill({
  status: 409, json: { error: { code: 'task_text_changed', message: 'The text was changed.', details: {
    prompt: 'Add `agentlog month`. It adds up a month as `agentlog week` does for a week:\n\n- one line for each week, and the sum\n- an earlier month as `2026-02`', criteria: '',
  } } },
})));
async function writeOver(page) {
  await page.getByRole('textbox', { name: 'Task', exact: true }).fill('Add agentlog month, and let it write CSV with --csv.');
  await button(page, 'Save').click();
  await page.getByText('This task was changed elsewhere').waitFor();
}
const SPEC = 'specs/api/device-sign-in.md';

const said = (id, text, by = {}) => ({ id, text, at: '2026-06-01T10:00:00Z', ...by });
const thread = (id, path, line, state, over) => (
  { id, folder: '', path, from: line, to: line, lines: '', state, sent: state === 'open' ? 0 : 1, ...over });
const givenComments = (address, answer) => (page) => page.route(address, (route) => route.fulfill({ json: answer }));

/** Comments on the changes of a task: two that the agent has or has answered, and one whose line is gone. */
const CSV = 'internal/report/csv.go';
const withThreads = steps(isAlone, givenComments(`**/tasks/${TASK.csv}/comments`, { threads: [
  thread('t1', CSV, 0, 'open', { lines: '\tweek := hours(all, now)', said: [said('d', 'Is this still used?')] }),
  thread('t2', CSV, 18, 'answered', { said: [
    said('a', 'Does the week begin on **Monday**? Finance needs that.'),
    said('b', 'Yes. `WeekStart` has always gone back to Monday, and a test now says so for a Sunday.', { agent: true }),
  ] }),
  thread('t3', CSV, 22, 'given', { said: [said('c', 'Round to a quarter of an hour, as `agentlog week` does.')] }),
] }));

/** Comments on a spec and on code. Those of others of a team come over a server that the demo is not connected to. */
const BACKUP = 'internal/entries/backup.go';
const toChat = { kind: 'chat', id: '', name: '' };
const toTask = { kind: 'task', id: TASK.csv, name: 'Export the hours as CSV' };
const withComments = givenComments('**/comments', { people: { bo: { name: 'Bo Li' } }, threads: [
  thread('s1', SPEC, 48, 'answered', { receiver: toChat, shared: true, said: [
    said('a', 'Is that still **enough**? The build server signs in once a month.', { person: 'bo' }),
    said('b', 'Yes: it signs in with a token of its own, which does not end. The spec says so now.', { person: 'bo', agent: true }),
  ] }),
  thread('s2', SPEC, 53, 'open', { receiver: toChat, said: [said('c', 'Also not with `--verbose`.')] }),
  thread('s4', SPEC, 31, 'resolved', { receiver: toChat, said: [said('i', 'What if the computer has no browser?'), said('j', 'Any other device will do. That is now the first sentence.', { agent: true })] }),
  thread('s3', SPEC, 0, 'open', { receiver: toChat, lines: '- Signing in with a password.', said: [said('d', 'Why is this out of scope?')] }),
  thread('c1', BACKUP, 24, 'open', { receiver: toTask, said: [said('e', 'Name the file after the day, so that they sort.')] }),
  thread('c2', BACKUP, 31, 'given', { receiver: toTask, said: [said('f', 'Close the file before it is renamed.')] }),
  thread('c3', BACKUP, 24, 'answered', { receiver: toTask, task: TASK.csv, said: [said('g', 'Say what happens when there are two on one day.'), said('h', 'Added that the later one replaces the first.', { agent: true })] }),
] });
/** A column of comments has a switch for them, and a page without one a line at its end. */
const showsResolved = async (page) => {
  const [inColumn, atEnd] = [page.getByRole('switch', { name: 'Resolved' }), button(page, /^1 resolved/)];
  await inColumn.or(atEnd).first().waitFor();
  await inColumn.or(atEnd).first().click();
};
const openMark = (page) => page.locator('mark').nth(1).click();
const openBackup = steps(row('internal'), row('entries'), row('backup.go'));
/** The end of the line with the cursor. On a phone nothing stands beside a line. */
const withHistory = async (page) => {
  await textOfFile(page).waitFor();
  if (!isNarrow(page)) await page.getByText('entries: a running entry survives a restart').waitFor();
};
const writeIn = async (page) => {
  await textOfFile(page).click();
  await page.keyboard.type('mine ');
};
/** The disk has no room for a file that is saved. */
const isFull = (address) => (page) => page.route(address, (route) => (route.request().method() !== 'PUT' ? route.fallback() : route.fulfill({
  status: 507, json: { error: { code: 'disk_full', message: 'The disk is full. Free some space, then try again.' } },
})));
/** Goes back to where the page begins, from folder to folder in a narrow window. */
const allFiles = async (page) => {
  if (!isNarrow(page)) return;
  for (const name of ['docs', 'All files']) await page.getByLabel(name, { exact: true }).click();
};

// An artifact of several files gets each of them, whatever way the browser asks for
// it in, and leads to its second page.
const openArtifact = (page) => page.getByRole('link', { name: 'The month in hours' }).click();
const pageOfParts = async (page) => {
  const frame = page.frameLocator('iframe');
  await frame.getByText('Agents worked on 19 of 22 days.').waitFor();
  await frame.getByText('112 hours in all.').waitFor();
  const missing = await frame.locator('body').evaluate(async (body) => {
    await document.fonts.ready;
    return [
      ...[...document.fonts].filter((f) => f.status !== 'loaded').map((f) => `the font ${f.family}`),
      ...[...body.querySelectorAll('img')].filter((i) => !i.naturalWidth).map((i) => i.src),
    ];
  });
  if (missing.length) throw new Error(`the page did not get ${missing.join(', ')}`);
  await frame.getByRole('link', { name: 'Hours by project' }).click();
  await frame.getByRole('heading', { name: 'Hours by project' }).waitFor();
};

/** Nobody has written an agent or a workflow of their own yet. */
const onlyBuiltIn = (page) => page.route(/\/api\/(agents|flows)(\?|$)/, async (route) => {
  const answer = await route.fetch();
  await route.fulfill({ response: answer, json: (await answer.json()).filter((one) => one.builtin) });
});

/** More tasks wait than the page of the agents lists. */
const muchToDo = withEvents({ '/tasks/stream': { snapshot: (tasks) => {
  const one = tasks.find((t) => t.id === TASK.csv);
  return [...tasks, ...['Round the hours to a quarter', 'Print the week on paper', 'Start with the name of the folder'].map((title, i) => ({ ...one, id: `e200000${i}-0000-4000-8000-000000000000`, title }))];
} } });

export const SCENES = {
  inbox: { at: '/inbox', before: muchWaits },
  'inbox-empty': { at: '/inbox', before: nothingWaits },
  'inbox-task': { at: `/inbox?task=${TASK.csv}`, before: muchWaits },
  board: { at: '/board' },
  'board-empty': { at: '/board', before: withoutTasks },
  'board-list': { at: '/board', before: shownAs({ layout: 'list' }) },
  'board-view': { at: '/board', before: inProjects(), open: tool('View'), wide: true },
  'board-finished': { at: '/board', before: shownAs({ finished: 'week' }), open: press('Finished tasks'), wide: true },
  'board-filtered': { at: '/board', open: look('Filter tasks', 'export') },
  'board-filtered-none': { at: '/board', open: look('Filter tasks', 'zebra') },
  'board-by-project': { at: '/board', before: steps(inProjects(), shownAs({ group: 'project' })) },
  'board-lanes': { at: '/board', before: steps(inProjects(), shownAs({ layout: 'lanes', cards: 'large' })), wide: true },
  'board-line': { at: '/board', before: standsStill, open: steps(lands, press('main')), wide: true },
  'board-letters': { at: '/board', before: steps(shownAs({ cards: 'large' }), talking), open: hasAsked },
  files: { at: '/files', before: withTouched },
  'files-folder': { at: '/files', open: row('docs') },
  'files-picture': { at: '/files?file=web/logo.png', before: asPicture },
  'files-found': { at: '/files', open: look('Find a file', 'back') },
  'file-open': { at: '/files', open: openFile },
  'file-readme': { at: '/files', open: row('README.md') },
  'file-source': { at: '/files', open: steps(openFile, showSource) },
  'file-history': { at: '/files?file=internal/entries/store.go&line=56', open: withHistory },
  'file-menu': { at: '/files', open: inRow('docs') },
  'file-new': { at: '/files', open: steps(newIn('docs'), (page) => page.getByRole('textbox', { name: 'File name' }).fill('usage.md'), keys('Enter')), refused: 409 },
  'file-delete': { at: '/files', open: inRow('docs', 'Delete') },
  'files-edited': { at: '/files', open: steps(openFile, showSource, writeIn, allFiles, openBackup, writeIn) },
  'file-comments': { at: '/files', before: withComments, open: steps(openBackup, (page) => (isNarrow(page) ? undefined : press('Show 2 comments on line 24')(page))) },
  'file-comment': { at: '/files', before: withComments, open: steps(openBackup, commentOnLine(12), (page) => page.getByRole('textbox', { name: 'Comment on line 12' }).fill('Why not next to the entries?')) },
  'file-comments-list': { at: '/files', before: withComments, open: press(/^Comments/) },
  'file-changed': { at: '/files', open: steps(openFile, showSource, changeBoth) },
  'file-changed-by-task': { at: '/files', before: withTouched, open: steps(openFile, showSource, changeBoth) },
  'file-not-saved': { at: '/files', before: isFull('**/explorer/file'), refused: 507, open: steps(openFile, showSource, writeIn, press('Save'), (page) => page.getByText('The file was not saved.').waitFor()) },
  'file-compare': { at: '/files', open: steps(openFile, showSource, changeBoth, press('Compare')) },
  'new-task': { at: '/board', open: keys('n') },
  'new-task-options': { at: '/board', open: steps(keys('n'), press('Insert')) },
  'new-task-schedule': { at: '/board', open: steps(keys('n'), press(/^Schedule/), press('Date')) },
  'new-task-full': { at: '/board', open: steps(keys('n'), writeTask) },
  'new-task-several': { at: '/board', open: steps(keys('n'), describe('Show the hours of each day.\n\nWrite a test for the export.\n\nSay in the README how to go back to an earlier copy.')) },
  'edit-task': { at: '/board', open: ofTask('Report of the month', 'Edit') },
  'new-task-team': { at: '/board', before: inTeam(null), open: steps(keys('n'), chooseAssignee) },
  'new-task-others': { at: '/board', before: inTeam(null), open: steps(keys('n'), chooseAssignee, (page) => page.getByRole('option', { name: /^Bo/ }).click(), (page) => page.getByRole('textbox', { name: 'Description' }).fill('The totals differ from the report by a quarter of an hour. Round each line first.')) },
  'new-task-workflow': { at: '/board', open: steps(keys('n'), press('Insert'), item('Workflow')) },
  'new-task-files': { at: '/board', open: steps(keys('n'), describe('The export leaves out the last day. See the picture.'), attach) },
  'new-task-issues': { at: '/board', before: onGitHub, open: steps(keys('n'), press('Insert'), item('Issue…'), (page) => page.getByRole('option').first().waitFor()) },
  'new-task-issues-none': { at: '/board', before: steps(onGitHub, noTracker), open: steps(keys('n'), press('Insert'), item('Issue…'), (page) => page.getByText('Connect Linear').first().waitFor()) },
  'new-task-issue': { at: '/board', before: onGitHub, open: steps(keys('n'), press('Insert'), item('Issue…'), (page) => page.getByRole('option', { name: /#41/ }).click(), (page) => page.getByRole('link', { name: /^#41/ }).waitFor()) },
  trash: { at: '/board', open: steps(inColumn('Done'), press('Trash')) },
  archive: { at: '/board', open: steps(inColumn('Done'), press(/^Archived/), (page) => button(page, /^Archived/).scrollIntoViewIfNeeded()) },
  'card-menu': { at: '/board', open: press('More for “Report of the month”'), wide: true },
  'task-text-changed': { at: '/board', before: hasOtherText, open: steps(ofTask('Report of the month', 'Edit'), writeOver), refused: 409 },
  automation: { at: '/board', open: tool(/^Automation/) },
  'automation-all': { at: '/board', before: everySwitch, open: tool(/^Automation/) },
  'automation-held': { at: '/board', before: heldBack, open: tool(/^Automation/) },
  'automation-stopped': { at: '/board', before: rests, open: steps(tool(/^Automation/), (page) => page.getByText('Stopped by an error').click()) },
  'task-detail': { at: task(TASK.signIn) },
  'task-full': { at: task(TASK.csv), open: pressIfShown('Full width'), wide: true },
  'task-from-elsewhere': { at: '/shipping', open: async (page) => { await page.evaluate((to) => { const { state } = history; history.pushState({ ...state, back: '/shipping', current: to, position: state.position + 1 }, '', to); location.reload(); }, task(TASK.csv)); await openTask(page).waitFor(); } },
  'task-beside-list': { at: task(TASK.csv), before: shownAs({ layout: 'list' }) },
  'task-beside-lanes': { at: '/board', before: steps(inProjects(), shownAs({ layout: 'lanes' })), open: async (page) => { await page.getByRole('link', { name: 'Export the week as CSV' }).click(); await openTask(page).waitFor(); }, wide: true },
  'task-beside-chat': { at: task(TASK.csv), open: async (page) => { const bar = page.locator('.topbar'); if (await button(bar, 'Chat').isVisible()) await button(bar, 'Chat').click(); else { await button(bar, 'More actions').click(); await item('Chat')(page); } }, wide: true },
  'task-on-map': { at: `/plan?view=map&task=${TASK.csv}` },
  'task-activity': { at: task(TASK.signIn, 'activity') },
  'task-activity-open': { at: task(TASK.signIn, 'activity'), open: opened(/Add the command/) },
  'task-activity-menu': { at: task(TASK.signIn, 'activity'), open: moreOfSteps },
  'task-activity-filter': { at: task(TASK.signIn, 'activity'), open: steps(moreOfSteps, item('Filter'), (page) => page.getByRole('searchbox', { name: 'Filter steps' }).fill('test')) },
  'task-activity-raw': { at: task(TASK.signIn, 'activity'), open: steps(moreOfSteps, (page) => page.getByRole('menuitemcheckbox', { name: 'Raw' }).click()) },
  'task-timeline': { at: task(TASK.signIn, 'activity'), open: press('Timeline') },
  'task-changes': { at: task(TASK.csv, 'changes'), before: withThreads, open: steps(pressIfShown('Full width'), comment) },
  'task-changes-beside': { at: task(TASK.csv, 'changes'), before: withThreads, open: comment, wide: true },
  'task-comments': { at: task(TASK.csv, 'changes'), before: withThreads, open: (page) => openTask(page).getByText(/sent/i).first().scrollIntoViewIfNeeded() },
  'task-reviewed': { at: task(TASK.csv, 'changes'), before: steps(withThreads, isTalkedAbout), open: async (page) => { const file = await fileOfDiff(page, CSV); await file.getByText('ISO weeks').scrollIntoViewIfNeeded(); } },
  'task-review-reply': { at: task(TASK.csv, 'changes'), before: isTalkedAbout, open: async (page) => { const file = await fileOfDiff(page, CSV); await button(file, `Reply to the comment on ${CSV}`).click(); } },
  'task-preview': { at: task(TASK.running, 'preview'), open: appShows },
  'task-preview-phone': { at: task(TASK.running, 'preview'), open: steps(appShows, pressIfShown('Phone'), press('Output'), (page) => openTask(page).getByText('GET /api/week').first().waitFor()) },
  'task-preview-idle': { at: task(TASK.csv, 'preview'), open: (page) => openTask(page).getByText('make dev').waitFor() },
  'task-preview-offer': { at: task(TASK.csv, 'preview'), before: steps(unsaid, suggests), open: (page) => page.getByRole('region', { name: 'Suggestion' }).waitFor() },
  'task-preview-form': { at: task(TASK.csv, 'preview'), before: steps(unsaid, suggests), open: steps(press('Edit…'), press('Add program')) },
  'task-preview-ended': { at: task(TASK.csv, 'preview'), before: ended, open: press('Quote') },
  'task-commits': { at: task(TASK.signIn, 'changes') },
  'task-test': { at: task(TASK.signIn, 'activity'), open: opened(/^Check the requirements/) },
  'task-requirements': { at: task(TASK.csv, 'overview'), open: steps(proven, opened(/^Names with commas/)) },
  'task-requirements-picture': { at: task(TASK.running, 'overview'), open: steps(proven, opened(/^The page says which project/)) },
  'task-waiting': { at: task(TASK.csv) },
  'task-in-line': { at: task(TASK.csv), before: standsStill, open: lands },
  'task-check-stops': { at: task(TASK.csv), before: checkStops, open: (page) => openTask(page).getByRole('button', { name: 'Retry merge' }).scrollIntoViewIfNeeded() },
  'task-resolved': { at: task(TASK.csv), before: resolved, open: (page) => openTask(page).getByRole('button', { name: 'Update pull request' }).scrollIntoViewIfNeeded() },
  'task-not-landed': { at: task(TASK.csv), before: didNotLand, open: (page) => openTask(page).getByText('Uncommitted changes').first().waitFor() },
  'board-others': { at: '/board', before: asked, open: (page) => page.getByText('New message from Chen').first().waitFor({ state: 'attached' }) },
  'task-others': { at: task(TASK.csv, 'overview'), before: asked, open: (page) => openTask(page).getByText('Which weeks does it export?').waitFor() },
  'task-asks': { at: task(TASK.csv), before: letters, open: (page) => openTask(page).getByText('No answer yet').first().waitFor({ state: 'attached' }) },
  'task-letters': { at: task(TASK.csv, 'activity'), before: letters, open: (page) => page.locator('.story').getByText('Answer from').scrollIntoViewIfNeeded() },
  'task-paused': { at: task(TASK.running, 'overview'), before: talking, open: (page) => openTask(page).getByText('Paused after 5 turns').first().waitFor() },
  'task-running': { at: task(TASK.signOut, 'activity') },
  'task-running-now': { at: task(TASK.signOut) },
  'task-message': { at: task(TASK.signOut, 'activity'), open: (page) => page.getByRole('textbox', { name: 'Message to the agent' }).click() },
  'task-reply-files': { at: task(TASK.csv, 'overview'), open: attach },
  'task-check': { at: task(TASK.csv, 'overview'), open: steps(proven, opened(/^make test/), opened(/^Every command/)) },
  'task-check-runs': { at: task(TASK.csv, 'overview'), before: checking, open: (page) => openTask(page).getByText('make test').first().waitFor() },
  'board-check-runs': { at: '/board', before: checking },
  'task-parts': { at: task(TASK.csv, 'overview'), before: inParts, open: (page) => openTask(page).getByText('separator', { exact: true }).waitFor() },
  'task-parts-cancelled': { at: task(TASK.csv, 'overview'), before: inParts, open: opened(/^1 cancelled/) },
  'task-parts-activity': { at: task(TASK.csv, 'activity'), before: inParts, open: (page) => page.locator('.story').getByText('Some countries need').scrollIntoViewIfNeeded() },
  'task-part': { at: task(TASK.csv, 'overview'), before: inParts, open: openPart },
  'task-part-whole': { at: task(TASK.csv, 'overview'), before: inParts, open: steps(openPart, pressIfShown('Full width')), wide: true },
  'task-part-menu': { at: task(TASK.csv, 'overview'), before: inParts, open: steps(openPart, (page) => button(page, 'More actions').last().click()) },
  'task-part-stop': { at: task(TASK.csv, 'overview'), before: inParts, open: steps(openPart, (page) => button(page, 'More actions').last().click(), item('Stop part')) },
  'board-parts': { at: '/board', before: inParts, open: (page) => page.getByText('1 of 4 parts').first().waitFor() },
  'task-review': { at: task(TASK.csv, 'overview'), open: opened(/^The hours equal/) },
  'task-review-runs': { at: task(TASK.csv, 'overview'), before: underReview, open: (page) => openTask(page).getByText('Reviewing').first().waitFor() },
  'task-review-passed': { at: task(TASK.csv, 'overview'), before: hasPassed, open: steps(proven, opened(/^Review/)) },
  'task-review-debate': { at: task(TASK.running, 'overview'), open: opened(/^app\.js:31/) },
  'task-prompt': { at: task(TASK.csv), open: steps(opened(/^Task/), opened(/^Details/)) },
  'task-details': { at: task(TASK.csv), before: changed({ [TASK.csv]: () => ({ depends_on: [TASK.signIn], from_chat: { chat: CHAT.polling } }) }), open: steps(opened(/^Details/), (page) => page.locator('.details').evaluate((e) => e.scrollIntoView({ block: 'center' }))) },
  'task-review-ways': { at: task(TASK.csv), open: press('More actions') },
  'task-workflow': { at: task(TASK.running, 'overview') },
  'task-workflow-activity': { at: task(TASK.running, 'activity') },
  'task-failed': { at: task(TASK.tags) },
  'task-backlog': { at: task(TASK.signInPage) },
  'task-starts-next': { at: task(TASK.signInPage), before: startsNext, open: (page) => openTask(page).getByText('Starts next').first().waitFor() },

  shipping: { at: '/shipping', before: onItsWay },
  'shipping-reviews': { at: '/shipping', before: onItsWay, open: steps(press(/^Reviews and checks of Export/), press('Log'), (page) => page.getByText('want Monday').waitFor()) },
  'shipping-release': { at: '/shipping', before: onItsWay, open: press('Release…') },
  'shipping-release-held': { at: '/shipping', before: releaseHeld, open: steps(press('Release…'), press('Release v0.5.0'), (page) => page.getByText('Allow…').waitFor()), refused: 409 },
  'shipping-release-failed': { at: '/shipping', before: releaseFailed, open: press(/^Reason of v0\.5\.0/) },
  'shipping-failing': { at: '/shipping', before: mainFails, open: press(/^Checks of main/) },
  'shipping-here': { at: '/shipping' },
  'shipping-no-releases': { at: '/shipping', before: neverReleased },
  'shipping-first': { at: '/shipping', before: undecided },
  'shipping-released': { at: '/shipping', before: allReleased },
  'shipping-several': { at: '/shipping', before: fourRepositories },
  'shipping-without-github': { at: '/shipping', before: withoutGitHub },
  'shipping-releases': { at: '/shipping?tab=releases', before: onItsWay, open: press('Changes of v0.4.0') },
  'shipping-untested': { at: '/shipping', before: withoutGitHub, open: chooseIn('Commits', 'Untested') },
  'shipping-unset': { at: '/shipping', before: notSetUp },
  'shipping-setup': { at: '/shipping', before: notSetUp, open: press('Set up…') },
  'shipping-change': { at: '/shipping', before: undecided, open: press('Change') },
  'shipping-commit': { at: '/shipping', open: aCommit },
  'shipping-commit-file': { at: '/shipping', open: steps(aCommit, (page) => page.locator('.diff-file').filter({ hasText: 'New' }).first().getByRole('button').click(), (page) => page.locator('.markdown-file').waitFor()) },
  'review-new': { at: REVIEW, before: toReview },
  'review-at-work': { at: REVIEW, before: isRead },
  review: { at: REVIEW, before: wasRead },
  'review-decided': { at: REVIEW, before: wasRead, open: steps(press('Keep'), press('Drop'), press(/^The choice has no effect/)) },
  'review-talk': { at: REVIEW, before: toReview, open: async (page) => { await opened(/^Changes/)(page); await fileOfDiff(page, 'internal/report/page.go'); await page.locator('.diff-below').getByText('a type of its own').scrollIntoViewIfNeeded(); } },
  'review-comment': { at: REVIEW, before: toReview, open: async (page) => { await opened(/^Changes/)(page); await fileOfDiff(page, 'internal/report/page.go'); await press('Comment on line 22')(page); } },
  production: { at: '/shipping', before: errorsInProduction, open: press(/^Details of TypeError: week/) },
  'production-older': { at: '/shipping?tab=errors', before: errorsInProduction, open: press('2 older') },
  'production-repair': { at: '/shipping', before: errorsInProduction, open: press('Fix') },
  'production-down': { at: '/shipping', before: addressDown },
  'production-silent': { at: '/shipping?tab=errors', before: allIsWell },
  'production-sources': { at: '/shipping?tab=errors', before: allIsWell, open: press('Sources…') },
  'production-connect': { at: '/settings?tab=shipping', open: steps(press('Set up…'), press('Sentry')) },

  chat: { at: chat(CHAT.polling) },
  plan: { at: '/plan?spec=specs/core/sync.md', settle: 2000 },
  'plan-diagram': { at: '/plan?spec=specs/core/sync.md', open: press('Enlarge diagram') },
  'plan-complete': { at: `/plan?spec=${SPEC}`, settle: 2000 },
  'plan-next': { at: '/plan' },
  'plan-next-narrow': { at: '/plan?view=next', narrow: true },
  'plan-outdated': { at: '/plan', before: answers('**/specs/stale-candidates*', OUTDATED), open: press(/outdated specs/) },
  'plan-changes': { at: '/plan?spec=specs/api/http.md', before: steps(answers('**/specs/stale-candidates*', OUTDATED), answers('**/specs/changes*', CHANGES)), open: press('Code changed') },
  'plan-facts': { at: '/plan?spec=specs/reports/csv-export.md', open: press('More') },
  'plan-list': { at: '/plan', open: async (page) => { await page.getByRole('treeitem', { name: /^api/ }).click(); } },
  'plan-by-status': { at: '/plan', before: shownAs({ group: 'status', order: 'changed' }, 'plan') },
  'plan-columns': { at: '/plan?view=columns', wide: true },
  'plan-columns-outdated': { at: '/plan?view=columns', before: answers('**/specs/stale-candidates*', OUTDATED), wide: true, open: (page) => page.getByText(/^\s*Outdated/).last().waitFor() },
  'plan-view': { at: '/plan', open: tool('View') },
  'plan-empty': { at: '/plan', before: withoutWork },
  'plan-prompt': { at: `/plan?task=${TASK.signInPage}` },
  'plan-in-the-app': { at: '/plan?spec=specs/core/sync.md', before: specsInApp, settle: 2000 },
  'plan-roadmap': { at: '/plan?spec=specs/README.md' },
  'plan-archived': { at: '/plan?spec=specs/core/sqlite.md' },
  'plan-dispatched': { at: '/plan?spec=specs/reports/csv-export.md' },
  'plan-comments': { at: `/plan?spec=${SPEC}`, before: withComments, open: openMark },
  'plan-comments-resolved': { at: `/plan?spec=${SPEC}`, before: withComments, open: showsResolved },
  // A phone begins with it.
  'chat-new': { at: CHATS, open: press('New chat') },
  'chat-begun': { at: '/schedule', open: newChat, wide: true },
  'chat-begun-in-project': { at: `/projects/${WEB}`, before: inProjects(), open: newChat, wide: true },
  'chats-many': { at: chat(CHAT.polling), before: steps(manyChats, fromChat), wide: true },
  'chats-menu': { at: '/schedule', before: steps(inProjects(), manyChats), open: rowMenu('Export for finance'), wide: true },
  'chats-rename': { at: '/schedule', before: manyChats, open: steps(rowMenu('Names of the commands'), item('Rename')), wide: true },
  'chats-folded': { at: '/schedule', before: steps(inProjects(), manyChats), open: foldAtEnd, wide: true },
  'chat-steps': { at: chat(CHAT.polling), open: (page) => page.locator('summary').first().click() },
  'chat-tasks': { at: chat(CHAT.next), open: (page) => page.getByText('Refuse an entry that ends').click() },
  'chat-changes': { at: chat(CHAT.next), before: boardChanges },
  'chat-news': { at: chat(CHAT.next), before: taskNews },
  'chat-rights': { at: chat(CHAT.polling), open: steps((page) => page.getByRole('textbox', { name: 'Message' }).first().click(), (page) => page.getByRole('combobox', { name: /^(Board changes: |看板更改：)/ }).click()) },
  'chat-failed': { at: chat(CHAT.failed) },
  'chat-running': { at: chat(CHAT.asked), before: answering },
  'chat-waiting': { at: chat(CHAT.polling), before: answering, open: steps(write('And who may read it?'), keys('Enter')) },
  'chat-files': { at: chat(CHAT.polling), before: answering, open: steps(write('And this one?'), attach) },
  'chat-commands': { at: chat(CHAT.polling), open: write('/') },
  'chat-attach': { at: chat(CHAT.polling), open: press('Insert') },
  'chat-attach-spec': { at: chat(CHAT.polling), open: steps(press('Insert'), item('Spec…')) },
  // A phone shows the model once somebody writes.
  'chat-model': { at: chat(CHAT.polling), open: steps((page) => page.getByRole('textbox', { name: 'Message' }).first().click(), press(/^(Model: |模型：)/)) },
  'chat-archived': { at: CHATS, before: archived, open: press(/^Archived/) },
  'chat-list': { at: CHATS, narrow: true },
  notes: { at: '/notes' },
  'notes-empty': { at: '/notes', before: answers('**/api/o/**/notes', { notes: [] }) },
  'notes-writing': { at: '/notes', open: (page) => page.getByRole('textbox', { name: 'New note' }).fill('Ask who may see the **export**') },
  'notes-nothing': { at: '/notes', open: look('Search notes', 'zebra'), settle: 900 },
  'notes-paste': { at: '/notes', open: press('Transcript') },
  note: { at: '/notes', open: openNote(/Plan the week/) },
  'note-proposal': { at: '/notes', open: steps(openNote(/Plan the week/), press(/^Entries that are there twice/)) },
  'note-transcript': { at: '/notes', open: steps(openNote(/Plan the week/), (page) => page.getByRole('tab', { name: 'Transcript' }).click()) },
  'note-transcript-none': { at: '/notes', open: steps(openNote(/Ideas for/), noteTab('Transcript', 'No transcript yet.')) },
  'note-brief': { at: '/notes', open: steps(openNote(/Look at the release/), (page) => page.getByRole('tab', { name: 'Brief' }).click()) },
  'note-changed': { at: '/notes', open: steps(openNote(/Ideas for/), changeNote), refused: 409 },
  'note-failed': { at: '/notes', open: openNote(/Call with/) },
  'notes-team': { at: '/notes', before: inTeam({ from: 'bo' }) },
  'note-share': { at: '/notes', before: inTeam(), open: steps(openNote(/Plan the week/), press('More actions')) },
  'note-shared': { at: '/notes', before: inTeam({ from: 'bo', kept: 'mine' }), open: openNote(/Plan the week/) },
  'note-record': { at: '/notes', open: steps(openNote(/Plan the week/), press('Record')) },
  'note-recording': {
    at: '/notes', before: takesSound,
    open: steps(openNote(/Plan the week/), press('Record'), press('Start'), (page) => page.getByRole('region', { name: 'Recording' }).getByText('0:01').waitFor()),
  },
  'note-listening': { at: '/notes', before: withSound({ ...LONG, state: 'listening', done: 0.4 }), open: openNote(/Plan the week/) },
  'note-not-heard': { at: '/notes', before: withSound({ ...LONG, state: 'failed', problem: 'refused' }), open: openNote(/Plan the week/) },
  'note-sound': {
    at: '/notes', before: withSound({ ...LONG, state: 'kept', heard: LONG.seconds, until: new Date(Date.now() + 7 * 86_400_000).toISOString() }),
    open: steps(openNote(/Plan the week/), (page) => page.getByRole('tab', { name: 'Transcript' }).click()),
  },
  'note-speaking': { at: '/notes', before: speaks, open: steps(openNote(/Ideas for/), press('Dictate'), (page) => button(page, 'Stop dictation').waitFor()) },
  whiteboard: { at: '/whiteboard', settle: 1500, foreign: '.excalidraw' },
  'whiteboard-shapes': { at: '/whiteboard', settle: 1500, foreign: '.excalidraw', open: ofDrawing('Shapes') },
  'whiteboard-background': { at: '/whiteboard', settle: 1500, foreign: '.excalidraw', open: ofDrawing('Background') },
  'whiteboard-edit': { at: '/whiteboard', settle: 1500, foreign: '.excalidraw', open: pressIfShown('Edit') },
  'whiteboard-empty': { at: '/whiteboard?drawing=week', settle: 1500, foreign: '.excalidraw' },
  'whiteboard-drawings': { at: '/whiteboard', settle: 1500, foreign: '.excalidraw', open: press('How the parts talk') },
  'whiteboard-more': { at: '/whiteboard', settle: 1500, foreign: '.excalidraw', open: more('More for “How the parts talk”') },
  'whiteboard-not-saved': { at: '/whiteboard', settle: 1500, foreign: '.excalidraw', before: isFull('**/whiteboards/*'), refused: 507, open: steps(pressIfShown('Edit'), movesAll, (page) => page.getByText('The drawing was not saved.').waitFor()) },
  // A phone has a field for it at its foot.
  'plan-spec-chat': { at: '/plan', open: async (page) => {
    if (page.viewportSize().width > 860) await press('New spec')(page);
    else await page.getByRole('textbox', { name: 'Describe a feature' }).fill('Print the week as a PDF, one page for each project.');
  } },
  'whiteboard-chat': { at: '/whiteboard', settle: 1500, foreign: '.excalidraw', open: tool('Chat', 'Chat about this') },
  'whiteboard-asked': { at: '/whiteboard', settle: 1500, foreign: '.excalidraw', open: steps(press('Spec'), (page) => page.getByRole('group', { name: 'Attached' }).waitFor()) },
  'file-chat': { at: '/files?file=internal/entries/store.go', open: tool('Chat', 'Chat about this') },
  'files-none': { at: '/files', before: (page) => page.route('**/files/touched', (route) => route.fulfill({ json: [] })) },
  artifacts: { at: '/artifacts' },
  'artifacts-none': { at: '/artifacts', before: answers('**/pages', { pages: [] }) },
  artifact: { at: '/artifacts', open: openArtifact },
  'artifact-of-parts': { at: '/artifacts', open: steps(openArtifact, pageOfParts) },
  'artifact-source': { at: '/artifacts', open: steps(openArtifact, showSource) },
  'artifact-edited': { at: '/artifacts', open: steps(openArtifact, showSource, writeIn, (page) => page.getByRole('link', { name: 'All artifacts' }).click()) },
  'artifact-chat': { at: '/artifacts', open: steps(openArtifact, tool('Chat', 'Chat about this')) },
  'artifact-delete': { at: '/artifacts', open: steps(openArtifact, (page) => page.locator('.topbar').getByRole('button', { name: /^More/ }).click(), item('Delete')) },
  agents: { at: '/settings?tab=agents' },
  'agents-busy': { at: '/settings?tab=agents', before: muchToDo, open: (page) => page.locator('.current-tasks__more').scrollIntoViewIfNeeded() },
  'agents-none': { at: '/settings?tab=agents', before: onlyBuiltIn },
  workflow: { at: '/settings?tab=agents&workflow=careful-change' },
  'workflow-built-in': { at: '/settings?tab=agents&workflow=implement' },
  'agent-template': { at: '/settings?tab=agents&new=agent&template=bugs' },
  'workflow-step': { at: '/settings?tab=agents&workflow=careful-change', open: press(/^Second reader/) },
  'workflow-work': { at: '/settings?tab=agents&workflow=careful-change', open: press(/^Implementation/) },
  'workflow-run': { at: '/settings?tab=agents&workflow=careful-change', open: press(/Show what is running/), wide: true },
  'workflow-new': { at: '/settings?tab=agents&new=workflow', open: press('Add agent') },
  'workflow-hands-on': { at: '/settings?tab=agents&workflow=careful-change', open: chooseIn('Order', 'Handoffs') },
  'workflow-try': { at: '/settings?tab=agents&workflow=careful-change', open: press('Try') },
  'workflow-gone': { at: '/settings?tab=agents&workflow=gone' },
  'agent-own': { at: '/settings?tab=agents&agent=planner' },
  'agent-new': { at: '/settings?tab=agents&new=agent' },
  'agent-no-files': { at: '/settings?tab=agents&new=agent&template=bugs', open: press('None') },
  'schedule-day': { at: '/schedule' },
  schedule: { at: '/schedule', open: press(/Talk to finance/) },
  'schedule-start-task': { at: '/schedule', open: steps(press(/Plan the week/), startTask) },
  'schedule-task': { at: '/schedule', open: press(/Look at the release/) },
  'schedule-week': { at: '/schedule?view=week' },
  'schedule-week-open': { at: '/schedule?view=week', open: steps(toTomorrow, press(/Talk to finance/)) },
  'schedule-found': {
    at: '/board', settle: 900,
    open: steps(search, (page) => page.keyboard.type('library'), (page) => page.getByRole('row', { name: /Go meetup/ }).waitFor(), keys('Enter')),
  },
  'schedule-failing': {
    at: '/schedule',
    before: answers('**/api/schedule?*', { problems: [{ account: 'a1', name: 'Team', code: 'refused', since: new Date().toISOString() }] }),
  },
  'schedule-new': { at: '/schedule', open: press('New event') },
  'schedule-new-with': { at: '/schedule', open: steps(press('New event'), press('Automation'), (page) => page.getByRole('dialog', { name: 'Automation' }).getByRole('switch', { name: 'Start task' }).click()) },
  'schedule-new-in': { at: '/schedule', before: withGoogle, open: steps(press('New event'), chooseIn('Calendar', /^changkun/)) },
  'schedule-of-series': { at: '/schedule', before: withGoogle, open: steps(press(/Yoga/), press('Edit event')) },
  'schedule-one-alone': { at: '/schedule', before: withGoogle, open: steps(press(/Yoga/), press('Edit event'), item('Event')) },
  'schedule-of-others': { at: '/schedule', before: withGoogle, open: press(/What counts as an hour/) },
  'schedule-invitation': { at: '/schedule', before: invitation, open: press(/What counts as an hour/) },
  'schedule-work': { at: '/schedule', open: steps(press('New event'), press('Task')) },
  'schedule-work-again': { at: '/schedule', open: steps(press('New event'), press('Task'), press(/^Schedule/), press('Repeat')) },
  routines: { at: '/schedule?tab=routines' },
  'routines-none': { at: '/schedule?tab=routines', before: withoutTasks },
  'routine-new': { at: '/schedule?tab=routines', open: press('New routine') },
  'routine-times': { at: '/schedule?tab=routines', open: steps(press('New routine'), press(/^Schedule/)) },
  'routine-edit': { at: '/schedule?tab=routines', open: press('Check the links of the docs') },
  'plan-map': { at: '/plan?view=map' },
  'plan-map-done': { at: '/plan?view=map', open: async (page) => { await page.getByRole('checkbox', { name: /^Done/ }).check(); } },
  'plan-map-outdated': { at: '/plan?view=map', before: answers('**/specs/stale-candidates*', OUTDATED), open: (page) => page.locator('span', { hasText: /^Outdated/ }).first().scrollIntoViewIfNeeded() },
  // A phone has the order alone, and a row there leads to the page of what it names.
  'plan-map-task': { at: '/plan?view=map', open: node('Task', '任务'), wide: true },
  'plan-map-routine': { at: '/plan?view=map', open: node('Routine', '定期任务'), wide: true },
  'plan-map-spec': { at: '/plan?view=map', open: node('Spec', '设计文档', 'Entries on two'), wide: true },
  'plan-map-spec-text': { at: '/plan?view=map', open: steps(node('Spec', '设计文档', 'Entries on two'), press('Open')), wide: true },
  analytics: { at: '/settings?tab=analytics' },
  'analytics-details': { at: '/settings?tab=analytics&view=details' },
  docs: { at: '/docs' },
  'docs-page': { at: '/docs/guide/board' },
  'docs-section': { at: '/docs/guide/configuration#sign-in-oidc', settle: 1200 },
  settings: { at: '/settings' },
  'settings-execution': { at: '/settings?tab=execution', before: everySwitch },
  'settings-prompts': { at: '/settings?tab=prompts' },
  'settings-prompt': { at: '/settings?tab=prompts', open: steps((page) => page.getByRole('main').locator('[aria-expanded=false]').first().click(), (page) => page.getByRole('main').getByRole('textbox').first().waitFor()) },
  'settings-execution-changed': { at: '/settings?tab=execution', before: answers('**/api/env', { max_checks: 4 }) },
  'settings-models': { at: '/settings?tab=models' },
  'settings-models-connected': { at: '/settings?tab=models', before: accounts(PERSON, SIGNED_IN, { claude: { works: true }, grok: { works: true } }) },
  'settings-models-failed': {
    at: '/settings?tab=models',
    before: accounts(PERSON, { by: 'shell' }, { claude: { works: false, answer: 'OAuth token has expired. Please obtain a new token or refresh your existing token.' }, others: { works: false, answer: 'The agent did not respond within 3 min. Check its sign-in and the network, then try again.' } }),
    open: press('Claude'),
  },
  'settings-models-none': { at: '/settings?tab=models', before: accounts(), open: press('Claude') },
  'settings-models-signing-in': { at: '/settings?tab=models', before: accounts({ state: 'waiting', by: undefined }), open: press('Claude') },
  'settings-models-changed': { at: '/settings?tab=models', before: answers('**/api/env', { review_model: 'gpt-6.2-sol', small_model: 'claude-haiku-4-5' }) },
  'settings-appearance': { at: '/settings?tab=appearance' },
  'settings-notifications': { at: '/settings?tab=notifications', open: (page) => page.getByRole('switch', { name: 'Daily summary' }).click() },
  'settings-notifications-ask': { at: '/settings?tab=notifications', notifications: 'default', before: answers('**/api/env', { shows_notices: true }), open: press('Slack') },
  'settings-notifications-blocked': { at: '/settings?tab=notifications', notifications: 'denied' },
  'settings-notifications-slack': { at: '/settings?tab=notifications', before: answers('**/api/slack', { connected: true, ended: false }) },
  'settings-notifications-slack-ended': { at: '/settings?tab=notifications', before: answers('**/api/slack', { connected: true, ended: true }), open: press('Slack') },
  'settings-devices': { at: '/settings?tab=devices', before: devices([{ id: 'd1', name: 'iPhone', added: '2026-12-20T10:00:00Z', seen: new Date().toISOString() }]) },
  'settings-devices-code': { at: '/settings?tab=devices', before: devices([]), open: press('Show code') },
  'settings-devices-here': { at: '/settings?tab=devices', before: answers('**/api/devices', { devices: [], ways: [], command: 'wallfacer run -addr :8403' }) },
  'settings-devices-none': { at: '/settings?tab=devices', before: answers('**/api/devices', { devices: [], ways: [] }) },
  connect: { at: '/connect' },
  'settings-organizations': { at: '/settings?tab=organizations', before: inTwo },
  'settings-organizations-none': { at: '/settings?tab=organizations', before: alone },
  'settings-organizations-joining': { at: '/settings?tab=organizations', before: joining },
  'settings-connections': { at: '/settings?tab=connections' },
  'settings-github': { at: '/settings?tab=github' },
  'settings-github-app': { at: '/settings?tab=github', open: press('Own app') },
  'settings-linear': { at: '/settings?tab=linear' },
  'settings-linear-connected': { at: '/settings?tab=linear', before: answers('**/api/linear', { connected: true, name: 'Changkun Ou' }) },
  'settings-calendars': { at: '/settings?tab=calendars', before: answers('**/api/calendars', CALENDARS) },
  'settings-recording': { at: '/settings?tab=recording' },
  'settings-recording-program': { at: '/settings?tab=recording', before: steps(speaks, answers('**/api/speech', SPEECH)) },
  'settings-recording-no-url': { at: '/settings?tab=recording', before: steps(speaks, answers('**/api/speech', { by: 'service', problem: 'no_address' })) },
  'settings-recording-service': {
    at: '/settings?tab=recording', before: steps(speaks, answers('**/api/speech', { by: 'service', problem: undefined, service: { address: 'https://speech.example.com', model: 'whisper-large', has_key: true } })),
  },
  'settings-computer': { at: '/settings?tab=computer', before: storage(4.2e9, 5) },
  'settings-computer-free': { at: '/settings?tab=computer', before: storage(4.2e9, 5), open: press('Free space') },
  'settings-backup-failed': { at: '/settings?tab=backup', before: answers('**/api/backup', BACKUPS), open: press('Change…') },
  unknown: { at: '/no-such-page' },

  project: { at: PROJECT, before: onProject() },
  'project-fresh': { at: PROJECT, before: onProject({ work: false }) },
  'project-begins': { at: `${PROJECT}?chat=new`, before: onProject() },
  'project-begins-empty': { at: `/projects/${EMPTY}?chat=new`, before: inProjects() },
  'project-two-fields': { at: `${PROJECT}?chat=new&tab=work&task=${TASK.csv}`, before: inProjects(), open: fieldsInLine, wide: true },
  'project-work': { at: `${PROJECT}?tab=work`, before: onProject(), narrow: true },
  'project-plan': { at: `${PROJECT}?tab=plan`, before: onProject() },
  'project-notes-tab': { at: `${PROJECT}?tab=notes`, before: onProject() },
  'project-first-chat': { at: `/projects/first?chat=${CHAT.polling}` },
  'project-first-new': { at: '/projects/first?chat=new' },
  'chat-task': { at: `${chat(CHAT.next)}&task=${TASK.csv}` },
  'project-history': { at: `${PROJECT}?view=history`, before: onProject() },
  'project-new-note': { at: `${PROJECT}?tab=notes`, before: onProject(), open: press('New note'), wide: true },
  'project-task': { at: `${PROJECT}?tab=work&task=${TASK.csv}`, before: inProjects() },
  'project-release': { at: `${PROJECT}?tab=work`, before: onProject(), open: press('Release') },

  projects: { at: '/board', before: inProjects(), open: openProjects },
  'projects-board': { at: '/board', before: inProjects() },
  'project-board': { at: '/board', before: inProjects(WEB) },
  'project-empty': { at: '/board', before: inProjects(EMPTY) },
  'project-edit': { at: '/board', before: inProjects(), open: steps(rowMenu('Website'), item('Edit…')), wide: true },
  'project-new': { at: '/projects', before: inProjects(), open: press('New project') },
  'project-menu': { at: '/schedule', before: inProjects(), open: rowMenu('Website'), wide: true },
  'projects-page': { at: '/projects', before: inProjects(), narrow: true },
  'projects-closed': { at: '/projects?closed=1', before: inProjects() },
  'projects-folded': { at: '/schedule', before: inProjects(), open: foldInPlace, wide: true },
  'projects-plan': { at: '/plan?spec=specs/reports/csv-export.md', before: inProjects(), wide: true },
  'project-new-task': { at: '/board', before: inProjects(WEB), open: keys('n') },
  'project-of-task': { at: task(TASK.csv), before: inProjects() },
  'project-chats': { at: `/projects/${WEB}`, before: inProjects() },
  'project-notes': { at: '/notes', before: inProjects() },
  'project-note': { at: '/notes', before: inProjects(), open: openNote(/Plan the week/) },
  'project-specs': { at: '/plan?spec=specs/core/sync.md', before: inProjects(), settle: 2000 },
  'project-routines': { at: '/schedule?tab=routines', before: inProjects() },

  search: { at: '/board', before: answering, open: search },
  'search-type': { at: '/board', open: steps(search, ofType('Files', 're')) },
  'search-typed': { at: '/board', open: steps(search, (page) => page.keyboard.type('re')), settle: 900 },
  'search-action': { at: '/board', open: steps(search, (page) => page.keyboard.type('new ')), settle: 900 },
  'search-nothing': { at: '/board', open: steps(search, (page) => page.keyboard.type('zebra')), settle: 900 },
  'search-notes': { at: '/board', open: steps(search, (page) => page.keyboard.type('plan the week'), (page) => page.getByRole('radio', { name: 'Notes' }).click()), settle: 900 },
  'search-events': { at: '/board', open: steps(search, ofType('Events', 'release')), settle: 600 },
  'search-actions': { at: '/board', open: steps(search, keys('Alt+Enter')) },
  shortcuts: { at: '/board', open: keys('?') },
  'chat-window': { at: '/board', open: press('Chat'), wide: true },
  'chat-window-long-name': { at: '/board', before: longNames, open: press('Chat'), wide: true },
  notice: { at: '/schedule?tab=routines', before: (page) => page.route('**/routines/*/trigger', (route) => route.fulfill({ json: {} })), open: steps(pressIfShown('Chat'), notice) },
  terminal: { at: '/board', open: tool('Terminal'), settle: 800, foreign: '.xterm' },
  workspaces: { at: '/board', open: press(/^Workspace:/), wide: true },
  'workspaces-of-two': { at: '/board', before: inTwo, open: press(/^Workspace:/), wide: true },
  'workspace-for-whom': {
    at: '/board', before: inTwo, wide: true, refused: 409,
    open: steps(press(/^Workspace:/), (page) => page.getByRole('combobox', { name: 'Search or enter a folder path' }).fill('~/projects/agentlog'), keys('Enter')),
  },
  'board-review-runs': { at: '/board', before: underReview, open: (page) => page.getByText('Reviewing').first().waitFor() },
  'workspace-settings': { at: '/settings?tab=workspace' },
  'workspace-settings-changed': { at: '/settings?tab=workspace', before: workspacesAre((w) => ({ ...w, max_checks: 2, max_turns_alone: 0, notes_hidden: true })) },
  'workspace-folder': { at: '/settings?tab=workspace', open: press('Add folder') },
  'workspace-delete': { at: '/settings?tab=workspace', open: press('Delete workspace…') },
  'workspace-specs': { at: '/settings?tab=workspace', before: specsApart, open: press('In the app') },
  'workspace-specs-move': { at: '/settings?tab=workspace', before: specsInApp, open: steps(press('In the app'), item('Move…')) },
  'workspace-specs-taken': { at: '/settings?tab=workspace', before: specsTaken, open: steps(press('In the app'), item('Move…'), press('Move 3 specs')), refused: 409 },
  'workspace-folder-specs': { at: '/settings?tab=workspace', before: specsApart, open: press(/^(Remove|移除) .*-cli$/) },
  'workspace-hooks': { at: '/settings?tab=hooks', before: hooked(false), open: press('Lint') },
  'workspace-hooks-checkout': { at: '/settings?tab=hooks', before: hooked(false), open: press(/^npm ci/) },
  'workspace-hooks-agent': { at: '/settings?tab=hooks', before: hooked(false), open: press('Simplify it.') },
  'workspace-hooks-own': { at: '/settings?tab=hooks', before: steps(hooked(true), suggests), open: steps(chooseIn('Repository', /Own hooks/), press('Add hook')) },
  'workspace-hooks-none': { at: '/settings?tab=hooks', before: workspacesAre((w) => ({ ...w, programs: [] })) },
  'workspace-hooks-file': { at: '/settings?tab=hooks', before: bringsHooks() },
  'workspace-hooks-read': { at: '/settings?tab=hooks', before: bringsHooks(), open: press(/^wallfacer\.yaml/) },
  'workspace-hooks-fault': { at: '/settings?tab=hooks', before: bringsHooks({ hooks: {}, fault: 'Line 12 of wallfacer.yaml has the unknown key “comand”.' }), open: press(/^wallfacer\.yaml/) },
  'workspace-hooks-after': { at: '/settings?tab=hooks', before: deploys, open: press('Deploy') },
  'workspace-hooks-after-task': { at: '/settings?tab=hooks', before: deploys, open: steps(press('Update the docs.'), press('More options')) },
  'workspace-review': { at: '/settings?tab=hooks', before: reviewedBy(), open: choose('Review') },
  'workspace-review-one': { at: '/settings?tab=hooks', before: reviewedBy({ review: 'one', reviewers: ['opus'] }), open: press('Options') },
  'workspace-review-consensus': { at: '/settings?tab=hooks', before: reviewedBy({ review: 'consensus', reviewers: ['opus', '', ''] }), open: press('Options') },
  'workspace-review-debate': { at: '/settings?tab=hooks', before: reviewedBy({ review: 'debate' }), open: press('Options') },
  'workspace-review-file': { at: '/settings?tab=hooks', before: bringsHooks({ hooks: { landing: [{ run: 'make check' }, { review: 'consensus', reviewers: ['opus', ''], all: true }] } }), open: press(/^wallfacer\.yaml/) },
  'workspace-start-command': { at: '/settings?tab=hooks', open: press('Edit start command') },
  'workspace-shipping': { at: '/settings?tab=shipping' },
  'workspace-inbox': { at: '/settings?tab=inbox', before: sourcesAre() },
  'workspace-inbox-label': { at: '/settings?tab=inbox', before: sourcesAre(), open: (page) => page.getByRole('group', { name: 'Linear issues' }).getByRole('button', { name: 'Ask me first' }).click() },
  'workspace-inbox-none': { at: '/settings?tab=inbox', before: sourcesAre((all) => ({ ...all, sources: all.sources.map((s) => ({ ...s, takes: 'off', label: '', places: s.id === 'github' ? s.places : [], connected: false })) })) },
  'workspace-inbox-held': { at: '/settings?tab=inbox', before: sourcesAre(({ sources: [github, ...rest] }) => ({ sources: [{ ...github, problem: 'The usage limit of the account is reached.' }, ...rest], held_by: 'Latere Labs' })) },
  'workspace-team': { at: '/settings?tab=team', before: steps(inTwo, opens((state) => ({ ...state, workspace: { ...state.workspace, organization: 'https://wallfacer.example.com/1' } }))) },
  'workspace-linear-teams': { at: '/settings?tab=linear-teams', before: onGitHub },
  'board-hooks-after': { at: '/board', before: afterMerging, open: steps(inColumn('Done'), (page) => page.getByText('“Deploy” failed').first().waitFor()) },
  'task-hooks-after': { at: task(TASK.signIn), before: afterMerging, open: (page) => openTask(page).getByText('Deploy', { exact: true }).first().waitFor() },
  'board-hooks-to-allow': { at: '/board', before: bringsHooks(), open: (page) => page.getByText('Hooks to allow').first().waitFor() },
  'workspaces-path': {
    at: '/board', before: answers('**/api/workspaces', { folder_window: false }), wide: true,
    open: steps(press(/^Workspace:/), (page) => page.getByRole('combobox', { name: 'Search or enter a folder path' }).fill('~/projects/agentlog')),
  },
  'first-start': {
    at: '/board', before: answers('**/api/workspaces', { workspaces: [], started_in: { folder: '/Users/me/projects/agentlog', branch: 'main', code: true } }),
  },
  'first-start-other': {
    at: '/board', before: answers('**/api/workspaces', { workspaces: [], started_in: { folder: '/Users/me/projects/agentlog', branch: 'main', code: true } }),
    open: press('Other folder'),
  },
  'first-start-nothing': {
    at: '/board', before: answers('**/api/workspaces', { workspaces: [], started_in: null }),
  },
  account: { at: '/board', open: press(/^Account and docs/), wide: true },
  'account-signed-in': { at: '/board', before: signedIn, open: press(/^Changkun Ou/), wide: true },
  'account-folded': { at: '/settings?tab=about', before: signedIn, open: foldInPlace, wide: true },
  folded: { at: '/board', open: foldInPlace, wide: true },
  // From one page to another by a key: the arrow leads back, in the bar where no open sidebar has it.
  earlier: { at: '/settings?tab=about', open: keys('p', 'p') },
  'earlier-folded': { at: '/settings?tab=about', open: steps(keys('p', 'p'), foldInPlace), wide: true },
  'earlier-list': { at: '/board', open: steps(keys('ControlOrMeta+,'), foldInPlace), wide: true },
  navigation: { at: '/board', open: press('More'), narrow: true },
  // The bar at the foot gives way to the terminal, and the sheet has its pages then.
  'navigation-alone': { at: '/board', open: steps(tool('Terminal'), press('Navigation')), settle: 800, foreign: '.xterm', narrow: true },

  'server-board': { at: '/o/acme', before: onServer() },
  'server-boards': { at: '/o/acme?board=shown', before: onServer() },
  'server-board-none': { at: '/o/acme', before: withoutBoards },
  'server-members': { at: '/o/acme?tab=members', before: onServer() },
  'server-shipping': { at: '/o/acme?tab=shipping', before: onServer() },
  'server-rules': { at: '/o/acme?tab=rules', before: onServer() },
  'server-account': { at: '/account', before: onServer() },
  'server-menu': { at: '/account', before: onServer(), open: press(/^Ada/) },
  'server-connect': { at: '/connect?code=BCDF-GHJK', before: onServer() },
  'server-connect-code': { at: '/connect', before: onServer() },
  'server-invitation': { at: '/invite/secret', before: onServer() },
  'server-first': { at: '/', before: inNone },
  'server-signin': { at: '/o/acme', before: signedOut, refused: 401 },
  'board-more': { at: '/board', open: press('More actions'), narrow: true },
  'board-done': { at: '/board', open: press(/^Done/), settle: 600, narrow: true },
};

/** How the browser is started: with a microphone that is a stand-in, which nobody has to allow. */
// On Linux it would move each letter to a whole pixel, which nobody sees on a screen of today.
export const BROWSER = { executablePath: process.env.SHELL_BIN, args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--font-render-hinting=none'] };

/** The value of --name on the command line. */
export function arg(name, fallback) {
  const i = process.argv.indexOf(`--${name}`);
  if (i === -1) return fallback;
  const next = process.argv[i + 1];
  return next === undefined || next.startsWith('--') ? true : next;
}

/** The scenes that --only names, or all of them. */
export function chosen() {
  const only = arg('only', '');
  const names = typeof only === 'string' && only ? only.split(',').map((s) => s.trim()) : Object.keys(SCENES);
  const unknown = names.filter((n) => !SCENES[n]);
  if (unknown.length) throw new Error(`no such scene: ${unknown.join(', ')}. There are: ${Object.keys(SCENES).join(', ')}`);
  return names;
}

// The browser repeats a failed request without its address, and Excalidraw asks
// for an event that browsers no longer give.
const NO_FAULT = /^Failed to load resource|^Permissions policy violation: unload/;

/** Opens a scene in a page of its own, so that nothing of one reaches the next. */
export async function visit(browser, base, name, { width, height, theme = 'light', scale = 1 }) {
  const scene = SCENES[name];
  const context = await browser.newContext({ viewport: { width, height }, deviceScaleFactor: scale, colorScheme: theme, reducedMotion: 'reduce', hasTouch: width <= 600 });
  // It runs in the frame of a page of the workspace too, which has no storage.
  await context.addInitScript((t) => { if (window === top) localStorage.setItem('wallfacer-theme', t); }, theme);
  await context.addInitScript((name) => { if (window === top) localStorage.setItem('wallfacer-language', name); }, LANGUAGE);
  // A browser without a window refuses notifications whatever it is told, which most people's does not.
  await context.addInitScript((is) => Object.defineProperty(Notification, 'permission', { get: () => is }), scene.notifications ?? 'granted');
  const page = await context.newPage();
  if (LANGUAGE !== 'en') inTheLanguage(page);
  const close = async () => {
    await page.unrouteAll({ behavior: 'ignoreErrors' }); // a request that a scene answers can still be under way
    await context.close();
  };
  page.setDefaultTimeout(PATIENCE);
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('response', (r) => { if (r.status() >= 400 && r.status() !== scene.refused) errors.push(`${r.request().method()} ${new URL(r.url()).pathname} answered ${r.status()}`); });
  page.on('console', (m) => { if (m.type() === 'error' && !NO_FAULT.test(m.text())) errors.push(m.text()); });
  try {
    await comesUp(page, scene, base, errors);
  } catch (e) {
    await close(); // nobody else can: the caller gets no page
    throw e;
  }
  return { page, errors, close };
}

// How long a screen may take for each step. A computer with much to do needs many times as long as
// one that is idle, and a screen that comes up is not waited for.
const PATIENCE = 30_000;

async function comesUp(page, scene, base, errors) {
  await scene.before?.(page);
  await page.goto(base + scene.at, { waitUntil: 'load' });
  // The streams of the console stay open, so the page is never idle. It is
  // ready once the frame stands and nothing says that it is loading.
  await page.locator('.app-main, .connect-page, .server').first().waitFor();
  await page.waitForFunction(() => !document.querySelector('[aria-busy="true"]')).catch(() => errors.push(`something is still loading after ${PATIENCE / 1000} seconds`));
  await page.waitForTimeout(400);
  await scene.open?.(page);
  await page.waitForFunction(() => !document.querySelector('.mermaid-drawing')).catch(() => errors.push(`a diagram is not drawn after ${PATIENCE / 1000} seconds`));
  await page.waitForTimeout(scene.settle ?? 300);
}

/** Runs work(item) over all items, a few at a time. */
export async function inParallel(items, count, work) {
  const queue = [...items];
  await Promise.all(Array.from({ length: count }, async () => { while (queue.length) await work(queue.shift()); }));
}
