// The app of the example project: its real files, in one page, with the week that its own
// development server has. The task "Show what is running on the page" adds a line above the table.
import markup from '../scripts/ui-shots/seed/project/06-web/web/index.html?raw';
import script from '../scripts/ui-shots/seed/project/06-web/web/app.js?raw';
import style from '../scripts/ui-shots/seed/project/06-web/web/style.css?raw';
import type { Preview } from '../src/api/types.gen';

export const RUNNING = '99999999-9999-4999-8999-999999999999';
/** Where the console says that it runs: from the working copy of the task, or from the folder. */
const ADDRESS = { task: 'http://localhost:5173/', folder: 'http://localhost:7171/' };

const hours = (h: number) => h * 3_600_000_000_000;
const WEEK = [
  { Project: 'website', Total: hours(11.5) }, { Project: 'agentlog', Total: hours(8.25) }, { Project: 'docs', Total: hours(3) }, { Project: 'mobile app', Total: hours(1.75) },
];
/** What the change of the task adds to the page and to its style. */
const LINE = '<p id="running">website, for 1 h 20 min</p>';
const ITS_STYLE = '#running { font-weight: 600; }';

export function pageOf(address: string): string {
  const [line, more] = address === ADDRESS.task ? [LINE, ITS_STYLE] : ['', ''];
  return markup
    .replace(/<link[^>]*>/, () => `<style>${style}${more}</style>`)
    .replace('<h1>', () => `${line}<h1>`)
    .replace(/<script[^>]*><\/script>/, () => `<script>const fetch = async () => ({ json: async () => (${JSON.stringify(WEEK)}) });\n${script}</script>`);
}

export function previewOf(of: string, phase: 'starting' | 'running'): Preview {
  const address = of === RUNNING ? ADDRESS.task : ADDRESS.folder;
  return { of, started_at: new Date().toISOString(), programs: [{ name: 'web', phase, framed: true, ...(phase === 'running' && { address }) }] };
}

export const printed = (of: string) => `$ make dev\nnode web/dev.mjs\n${of === RUNNING ? ADDRESS.task : ADDRESS.folder}\nGET /\nGET /style.css\nGET /app.js\nGET /api/week\n`;
