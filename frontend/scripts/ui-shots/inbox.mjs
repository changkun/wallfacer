// What waits in the demo, and beside it what a repository on GitHub, a team and another workspace
// would have in the Inbox.
import { TASK } from './ids.mjs';
import { onItsWay, READY, REVIEWED } from './shipping.mjs';
import { inProjects, WEB } from './projects.mjs';

const ago = (minutes) => new Date(Date.now() - minutes * 60_000).toISOString();
const sha = (part) => part.repeat(5);
const repository = { folder: '/agentlog', name: 'agentlog', branch: 'main' };
const WEBSITE = { id: WEB, name: 'Website' };

const items = (workspace) => {
  const item = (kind, title, why, minutes, over) => ({ id: `${kind} ${title}`, kind, workspace, project: null, title, why, at: ago(minutes), path: '/shipping?repository=agentlog', repository: null, ...over });
  return [
    item('message', 'Export the week as CSV', 'Bo: Which weeks does it export? We need ISO weeks for the costs.', 4, { project: WEBSITE, path: `/board?task=${TASK.csv}&tab=overview` }),
    item('branch', 'main fails in agentlog', 'Since “cli: sign in with a device code”', 17, { repository }),
    item('change', READY.task.title, 'Ready to merge', 32, { repository, change: READY, path: `/board?task=${READY.task.id}` }),
    item('change', REVIEWED.pull.title, 'Waiting for your review', 51, { repository, change: REVIEWED, path: `/shipping/review?folder=%2Fagentlog&number=${REVIEWED.pull.number}` }),
    item('deployment', 'Deployment to production', 'Waiting for approval', 74, {
      repository, deployment: { environment: 'production', commit: sha('37f0b815'), at: ago(74), url: 'https://github.example/mara/agentlog/actions/runs/9', state: 'running', waits: true },
    }),
    item('hooks', 'Hooks to allow in charts', 'No task starts until you allow them', 95, { workspace: 'charts', path: '/settings?tab=hooks&repository=%2Fcharts' }),
    item('note', 'Plan the week', '2 proposals', 190, { project: WEBSITE, path: '/notes' }),
    item('release', 'v0.5.0 of agentlog was not released', 'The tag could not be pushed: GitHub allows only maintainers to create tags that begin with v', 410, { repository }),
  ];
};
const latestFirst = (a, b) => b.at.localeCompare(a.at);

/** Has the server answer with the Inbox that change makes of that of the demo. */
const has = (change) => async (page) => {
  await inProjects()(page);
  await onItsWay(page);
  await page.route('**/api/inbox', async (route) => {
    const answer = await route.fetch();
    await route.fulfill({ response: answer, json: change(await answer.json()) });
  });
};
const all = (inbox) => {
  const [{ workspace }] = inbox.items;
  const own = inbox.items.map((item) => ([TASK.csv, TASK.running].includes(item.task?.id) ? { ...item, project: WEBSITE } : item));
  return { ...inbox, items: [...own, ...items(workspace)].sort(latestFirst) };
};

export const nothingWaits = has(() => ({ items: [], unread: [] }));
/** With another workspace, which has something as well. */
export const muchWaits = async (page) => {
  await has(all)(page);
  await page.route('**/api/workspaces', async (route) => {
    const answer = await route.fetch();
    const { workspaces: [demo], ...rest } = await answer.json();
    const folder = `${demo.folders[0]}-charts`;
    const charts = { ...demo, id: 'charts', name: 'Charts', folders: [folder], specs_at: { [folder]: demo.specs_at[demo.folders[0]] } };
    await route.fulfill({ response: answer, json: { ...rest, workspaces: [demo, charts] } });
  });
};
