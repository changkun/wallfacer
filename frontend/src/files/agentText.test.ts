import { beforeEach, expect, it } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import type { PageFile } from '../api/types';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { openWorkspace, press, serve, settle, show, stores } from '../../tests/page';
import AgentText from './AgentText.vue';

const page = (path: string, folder = '/kept/one/pages'): PageFile => ({ folder, path, part: false, url: '', size: 1, modified: '' });
const links = () => [...document.querySelectorAll('a')].map((a) => a.textContent);

let pinia: ReturnType<typeof stores>;
let pages: PageFile[];
beforeEach(() => { pinia = stores(); pages = [page('Release plan.html'), page('talk/index.html')]; });

/** Shows what agents wrote; the first text can become longer. */
async function write(...texts: string[]) {
  const server = serve({ 'GET /pages': () => ({ pages }) });
  const first = ref(texts[0]);
  const { router } = await show(defineComponent(() => () => [first.value, ...texts.slice(1)].map((text) => h(AgentText, { text }))), { pinia });
  await settle();
  return { router, asked: () => server.calls.length, goOn: async (text: string) => { first.value += text; await settle(); } };
}

it('leads to the artifact that the agent made, by its name', async () => {
  const { router } = await write('The slides are in `Release plan.html`, the talk in [the talk](talk/index.html), and `style.html` is yours.');
  expect(links()).toEqual(['Release plan.html', 'the talk']);
  await press('Release plan.html');
  expect(router.currentRoute.value.fullPath).toBe('/artifacts?file=/kept/one/pages/Release+plan.html');
});

it('leads there as well when the agent gives the whole path', async () => {
  const { router } = await write('It is `/kept/one/pages/Release plan.html`, beside `/etc/Release plan.html`.');
  expect(links()).toEqual(['/kept/one/pages/Release plan.html']);
  await press('/kept/one/pages/Release plan.html');
  expect(router.currentRoute.value.query.file).toBe('/kept/one/pages/Release plan.html');
});

it('leads to a line of a spec that is in the app', async () => {
  openWorkspace('one', ['/work/app']);
  useOpenWorkspaceStore().state!.workspace.specs_at['/work/app'] = { folder: '', dir: '/kept/specs/app-1/specs', kept: 1 };
  const { router } = await show(AgentText, { pinia, props: { text: 'See `/kept/specs/app-1/specs/local/a.md:12`.', folders: ['/work/app'] } });
  await press('/kept/specs/app-1/specs/local/a.md:12');
  expect(router.currentRoute.value.path).toBe('/files');
  expect(router.currentRoute.value.query).toEqual({ file: '/kept/specs/app-1/specs/local/a.md', line: '12' });
});

it('knows a page that was made while the agent wrote', async () => {
  const { goOn } = await write('I begin with `Release plan.html`. ');
  pages = [...pages, page('Costs.html')];
  await goOn('Then come the `Costs.html`.');
  expect(links()).toEqual(['Release plan.html', 'Costs.html']);
});

it('asks for the pages once, and not at all when none is named', async () => {
  expect((await write('Nothing to see.', 'It is in `main.go`.')).asked()).toBe(0);
  document.body.replaceChildren();
  expect((await write('See `a.html`.', 'See `b.html`.', 'See `c.png`.')).asked()).toBe(1);
});
