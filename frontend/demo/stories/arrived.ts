// An issue and an error of the released app that are no task yet. An agent has read each and has
// written its task.
import type { InboxItem, InboxProposal } from '../../src/api/types.gen';
import { said } from '../film/words';
import { REPOSITORY } from '../outside';

export const ERROR = { source: 's1', id: '4107', title: 'TypeError: week is undefined' };
export const ISSUE = said('A run that starts on Sunday evening is missing on Monday', '周日晚上开始的记录，到周一就不见了');
const NUMBER = '45';

const ofIssue: InboxProposal = {
  title: said('Count the part of a run that falls into the week', '计入跨周记录在本周的部分'),
  text: said('`Week` in `internal/report/week.go` leaves out every entry that began before Monday. When an agent starts on Sunday evening and works on after midnight, its hours of Monday are missing. Count the part of the entry from Monday on.',
    '`internal/report/week.go` 中的 `Week` 会跳过周一之前开始的所有记录。如果 agent 周日晚上开始，过了午夜仍在运行，周一的时长就没有计入。请计入这条记录从周一开始的部分。'),
  done: [
    said('An entry from Sunday 22:00 to Monday 06:00 counts 6 hours in the new week', '从周日 22:00 到周一 06:00 的记录，在新的一周计入 6 小时'),
    said('A test covers an entry over midnight', '有测试覆盖跨午夜的记录'),
  ],
  like: { id: '77777777-7777-4777-8777-777777777777', title: 'Report of the month' }, same: false,
};
const ofError: InboxProposal = {
  title: said('Wait for the answer before the page shows the week', '等到数据返回后再显示本周'),
  text: said('`web/report.js` reads `week` on line 14 before `/api/week` has answered. On a slow connection it is still undefined, and the page stays empty. Wait for the answer, and say until then that the week is loading.',
    '`web/report.js` 第 14 行在 `/api/week` 返回之前就读取了 `week`。网络较慢时，它仍是 undefined，页面会一直空白。请等待数据返回，在此之前显示正在加载。'),
  done: [
    said('The page opens on a slow connection', '网络较慢时页面也能打开'),
    said('The page says that the week is loading', '加载期间页面显示正在加载'),
  ],
  like: null, same: false,
};

const minutesAgo = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

/** What waits of these when the demo begins. */
export const arrived = (workspace: string, project: InboxItem['project']): InboxItem[] => {
  const both = { workspace, project, repository: null };
  return [
    {
      ...both, id: `issue ${NUMBER}`, kind: 'issue', title: ISSUE, why: `GitHub issue #${NUMBER}`, at: minutesAgo(4), path: '/inbox',
      event: { id: `issue ${NUMBER}`, source: 'github', url: `${REPOSITORY}/issues/${NUMBER}`, proposal: ofIssue },
    },
    {
      ...both, id: `error ${ERROR.id}`, kind: 'error', title: ERROR.title, why: 'New error in production', at: minutesAgo(14), path: '/shipping',
      event: { id: `error ${ERROR.id}`, source: 'errors', url: `https://sentry.example/issues/${ERROR.id}/`, proposal: ofError },
    },
  ];
};

/** The prompt of the task: what the agent wrote, and what it has read. */
export const promptOf = ({ title, event }: InboxItem) => `${event?.proposal?.text}\n\n> ${title}\n\n${event?.url}`;
