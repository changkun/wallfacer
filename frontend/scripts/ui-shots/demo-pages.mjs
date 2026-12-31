// The pages of the console that the demo of the website has. The recorder opens each to see
// what it asks for, and the test of the demo opens each to see that it is there.
import { CHAT, ROUTINE, TASK } from './ids.mjs';

const TABS = ['overview', 'activity', 'changes'];
const SETTINGS = [
  'execution', 'models', 'agents', 'prompts', 'appearance', 'notifications', 'recording', 'workspace', 'hooks', 'shipping', 'inbox', 'team', 'linear-teams',
  'analytics', 'connections', 'organizations', 'devices', 'computer',
];

/** A chat in which the agent did not start. The guide shows it, and a visitor would take it for a fault of the demo. */
export const LEFT_OUT = [CHAT.failed];

export const PAGES = [
  '/board', '/inbox', '/projects', '/projects/first', '/projects/first?view=history', `/projects/first?chat=${CHAT.polling}`, '/projects/first?tab=work', '/projects/first?tab=plan', '/projects/first?tab=notes',
  ...Object.values(CHAT).filter((id) => !LEFT_OUT.includes(id)).map((id) => `/chat?chat=${id}`), '/chat?chat=new', '/chat?view=history',
  '/plan', '/plan?view=columns', '/plan?view=map', '/plan?view=next', '/plan?spec=specs/reports/csv-export.md', `/plan?task=${TASK.signInPage}`,
  '/notes', '/schedule', '/schedule?view=week', '/schedule?tab=routines', '/shipping', '/shipping?tab=releases', '/shipping?tab=errors', '/shipping/review?folder=/home/me/agentlog&number=39',
  '/files', '/files?file=internal/entries/store.go&line=56', '/artifacts', '/whiteboard', '/docs', '/docs/guide/board',
  ...SETTINGS.map((tab) => `/settings?tab=${tab}`), '/settings?tab=agents&workflow=careful-change', '/settings?tab=agents&agent=planner', '/settings?tab=analytics&view=details', '/settings?tab=analytics&view=time',
  '/no-such-page',
];
export const TASK_PAGES = [...Object.values(TASK), ROUTINE.links].flatMap((id) => TABS.map((tab) => `/board?task=${id}&tab=${tab}`)).concat(`/board?task=${TASK.csv}&tab=preview`);
