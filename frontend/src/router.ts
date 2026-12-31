import type { LocationQuery, RouteLocationPathRaw, RouteRecordRaw } from 'vue-router';
import { AGENTS, agentsAt, ARTIFACTS, BOARD, CHAT, CONNECT, FILES, INBOX, MAP, PROJECTS, SHIPPING, WHITEBOARD, workflowLink } from './lib/links';
import { isPath } from './lib/paths';
import { homeRoute } from './shell/home';

declare module 'vue-router' {
  interface RouteMeta {
    /** The page shows a workspace, and the first-run page stands in for it while there is none. */
    needsWorkspace?: boolean;
    /** The page has no frame around it, and is none to come back to. */
    alone?: boolean;
    /** No page has this address. */
    unknown?: boolean;
  }
}

const needsWorkspace = { needsWorkspace: true };

const withQuery = (to: RouteLocationPathRaw, query: LocationQuery): RouteLocationPathRaw => ({ ...to, query: { ...query, ...to.query } });

/** The two views of the calendar were tabs of the page. */
function formerCalendar({ tab, ...query }: LocationQuery): true | RouteLocationPathRaw {
  const view = tab === 'week' ? 'week' : tab === 'agenda' ? 'list' : undefined;
  return view ? { path: '/schedule', query: { ...query, view } } : true;
}

/** A chat was called a thread, and had a list of all with another name. */
function formerChat({ thread, view, ...query }: LocationQuery): true | RouteLocationPathRaw {
  if (!thread && view !== 'all' && view !== 'chat') return true;
  return { path: CHAT, query: { ...query, ...(thread && { chat: thread }), ...(view === 'all' && { view: 'history' }) } };
}

/** Artifacts were files in a folder of the first repository, and an address named one by its place there. */
function formerArtifact({ file, ...query }: LocationQuery): true | RouteLocationPathRaw {
  return typeof file === 'string' && file && !isPath(file) ? { path: FILES, query: { ...query, file: `artifacts/${file}` } } : true;
}

export const routes: RouteRecordRaw[] = [
  { path: '/', redirect: homeRoute },
  { path: '/board', component: () => import('./board/BoardPage.vue'), meta: needsWorkspace },
  { path: INBOX, component: () => import('./inbox/InboxPage.vue'), meta: needsWorkspace },
  { path: PROJECTS, component: () => import('./projects/ProjectsPage.vue'), meta: needsWorkspace },
  { path: `${PROJECTS}/:project`, component: () => import('./projects/ProjectPage.vue'), meta: needsWorkspace },
  { path: CHAT, component: () => import('./chat/ChatPage.vue'), meta: needsWorkspace, beforeEnter: ({ query }) => formerChat(query) },
  { path: '/plan', component: () => import('./plan/PlanPage.vue'), meta: needsWorkspace },
  { path: '/notes/:id?', component: () => import('./notes/NotesPage.vue'), meta: needsWorkspace },
  { path: SHIPPING, component: () => import('./shipping/ShippingPage.vue'), meta: needsWorkspace },
  { path: `${SHIPPING}/commit`, component: () => import('./shipping/CommitPage.vue'), meta: needsWorkspace },
  { path: `${SHIPPING}/review`, component: () => import('./shipping/review/ReviewPage.vue'), meta: needsWorkspace },
  { path: WHITEBOARD, component: () => import('./whiteboard/WhiteboardPage.vue'), meta: needsWorkspace },
  { path: FILES, component: () => import('./files/FilesPage.vue'), meta: needsWorkspace },
  { path: ARTIFACTS, component: () => import('./files/ArtifactsPage.vue'), meta: needsWorkspace, beforeEnter: ({ query }) => formerArtifact(query) },
  { path: '/schedule', component: () => import('./schedule/SchedulePage.vue'), meta: needsWorkspace, beforeEnter: ({ query }) => formerCalendar(query) },
  { path: '/settings', component: () => import('./settings/SettingsPage.vue') },
  { path: CONNECT, component: () => import('./shell/ConnectPage.vue'), meta: { alone: true } },
  { path: '/docs/:slug(.*)?', component: () => import('./docs/LocalDocsPage.vue') },
  // Addresses these pages had before.
  { path: '/dashboard', redirect: BOARD },
  { path: '/chat/:chat', redirect: ({ params, query }) => ({ path: CHAT, query: { ...query, chat: String(params.chat) } }) },
  { path: '/agents/:rest(.*)*', redirect: ({ path, query }) => withQuery(agentsAt(path), query) },
  { path: '/workflows', redirect: AGENTS },
  { path: '/flows', redirect: AGENTS },
  {
    path: '/agent-graph',
    redirect: ({ query: { fleet, ...query } }) => withQuery(typeof fleet === 'string' && fleet ? workflowLink(fleet) : AGENTS, query),
  },
  { path: '/mission', redirect: MAP },
  { path: '/map', redirect: MAP },
  {
    path: '/analytics',
    redirect: ({ query: { tab, ...query } }) => ({
      path: '/settings', query: { ...query, tab: 'analytics', ...(tab === 'time' || tab === 'timing' ? { view: 'time' } : {}) },
    }),
  },
  { path: '/routines', redirect: { path: '/schedule', query: { tab: 'routines' } } },
  { path: '/:pathMatch(.*)*', component: () => import('./shell/UnknownPage.vue'), meta: { unknown: true } },
];
