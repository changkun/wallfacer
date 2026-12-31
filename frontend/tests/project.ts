// The page of a project, or of a chat of none, below the bar of the console, over a server with what a workspace has.
import { defineComponent, h, type Component } from 'vue';
import { RouterView, type RouterHistory } from 'vue-router';
import type { ChatSession, Task } from '../src/api/types';
import ChatPage from '../src/chat/ChatPage.vue';
import ProjectPage from '../src/projects/ProjectPage.vue';
import Topbar from '../src/shell/Topbar.vue';
import { useTaskStore } from '../src/stores/tasks';
import ConfirmDialog from '../src/ui/ConfirmDialog.vue';
import Toaster from '../src/ui/Toaster.vue';
import { serveChats } from './chat';
import { control, press, settle, show, textsIn, wordsOf, type Answers, type stores } from './page';
import { withProjects } from './projects';
import { aPage } from './shipping';

const Console = defineComponent((props: { beside?: Component }) => () => [props.beside && h(props.beside), h(Topbar), h(RouterView), h(ConfirmDialog), h(Toaster)], { props: ['beside'] });
const routes = [
  { path: '/projects/:project', component: ProjectPage },
  { path: '/chat', component: ChatPage },
  { path: '/:rest(.*)*', component: { template: '<main>Elsewhere</main>' } },
];

interface Has<Call extends string> {
  pinia: ReturnType<typeof stores>;
  at?: string;
  tasks?: Task[];
  chats?: ChatSession[];
  answers?: Answers<Call>;
  history?: RouterHistory;
  /** Another part of the frame. */
  beside?: Component;
}

/** Shows it. There are the projects General and Reports, unless the test has said otherwise before. */
export async function openProject<Call extends string>({ pinia, at = '/projects/p1', tasks = [], chats = [], answers, history, beside }: Has<Call>) {
  const server = serveChats(chats, {
    'GET /shipping': aPage({ repositories: [] }), 'GET /tasks/sizes': { sizes: {} }, 'GET /tasks/archived': { tasks: [], next: '', total: 0 }, 'GET /notes': { notes: [] },
    'GET /tasks/{id}/spans': { spans: [] }, 'GET /tasks/{id}/evidence': { requirements: [] }, 'GET /tasks/{id}/turn-usage': [], 'GET /tasks/{id}/comments': { threads: [] },
    'GET /tasks/{id}/pr': { repositories: [], offered: false }, 'GET /tasks/{id}/shipping': { ways: [] }, 'GET /tasks/{id}/events': { events: [], next_after: 0, has_more: false, total_filtered: 0 },
    ...answers,
  } as Answers<Call>);
  useTaskStore().replace(tasks);
  await withProjects();
  const { router } = await show(Console, { pinia, at, routes, history, props: { beside } });
  return { ...server, router };
}

/** A part of the page, by its name. */
export const part = (name: string) => document.querySelector<HTMLElement>(`main [aria-label="${name}"]:not(svg)`);
/** The lines of a part of the work or the plan, each with what is beside it. */
export const lines = (name: string) => [...part(name)?.querySelectorAll('li') ?? []].map(textsIn);
export const parts = () => [...document.querySelectorAll('.project-side section[aria-label]')].map((el) => el.getAttribute('aria-label'));
export const side = () => wordsOf(document.querySelector('.project-side__content')!);
/** The names in the bar at the foot of a phone, and the one that is open. */
const atBottom = (which = '') => [...document.querySelectorAll<HTMLElement>(`nav[aria-label="Project"] ${which || 'button'}`)].map((e) => e.getAttribute('aria-label') ?? wordsOf(e));
export const partsAtBottom = () => atBottom();
export const partAtBottom = () => atBottom('[aria-current]')[0];
/** The name of the tab that is open, without the number beside it. */
export const openTab = () => document.querySelector('[role="tab"][aria-selected="true"]')?.firstChild?.textContent?.trim();
export async function goTo(tab: string) {
  document.querySelectorAll<HTMLElement>('[role="tab"]').forEach((t) => { if (t.textContent?.startsWith(tab)) t.click(); });
  await settle();
}
export async function choose(menu: string, item: string) {
  await press(menu);
  control(item, document.querySelector('[role="menu"]')!).click();
  await settle();
}
