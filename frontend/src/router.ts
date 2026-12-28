import type { RouteRecordRaw } from 'vue-router';
import { AGENTS, BOARD, CONNECT, FILES, MAP, SHIPPING } from './lib/links';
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

export const routes: RouteRecordRaw[] = [
  { path: '/', redirect: homeRoute },
  { path: '/board', component: () => import('./board/BoardPage.vue'), meta: needsWorkspace },
  { path: '/chat', component: () => import('./chat/ChatPage.vue'), meta: needsWorkspace },
  { path: '/plan', component: () => import('./plan/PlanPage.vue'), meta: needsWorkspace },
  { path: '/notes/:id?', component: () => import('./notes/NotesPage.vue'), meta: needsWorkspace },
  { path: SHIPPING, component: () => import('./shipping/ShippingPage.vue'), meta: needsWorkspace },
  { path: `${SHIPPING}/commit`, component: () => import('./shipping/CommitPage.vue'), meta: needsWorkspace },
  { path: `${SHIPPING}/review`, component: () => import('./shipping/review/ReviewPage.vue'), meta: needsWorkspace },
  { path: '/whiteboard', component: () => import('./whiteboard/WhiteboardPage.vue'), meta: needsWorkspace },
  { path: FILES, component: () => import('./files/FilesPage.vue'), meta: needsWorkspace },
  { path: `${AGENTS}/:rest(.*)*`, component: () => import('./agents/AgentsPage.vue'), meta: needsWorkspace },
  { path: '/schedule', component: () => import('./schedule/SchedulePage.vue'), meta: needsWorkspace },
  { path: '/settings', component: () => import('./settings/SettingsPage.vue') },
  { path: CONNECT, component: () => import('./shell/ConnectPage.vue'), meta: { alone: true } },
  { path: '/docs/:slug(.*)?', component: () => import('./docs/LocalDocsPage.vue') },
  // Addresses these pages had before.
  { path: '/dashboard', redirect: BOARD },
  { path: '/workflows', redirect: AGENTS },
  { path: '/flows', redirect: AGENTS },
  {
    path: '/agent-graph',
    redirect: ({ query: { fleet, ...query } }) => ({ path: typeof fleet === 'string' && fleet ? `${AGENTS}/workflow/${encodeURIComponent(fleet)}` : AGENTS, query }),
  },
  { path: '/mission', redirect: MAP },
  { path: '/map', redirect: MAP },
  {
    path: '/artifacts',
    redirect: ({ query: { file, ...query } }) => ({ path: FILES, query: { ...query, ...(typeof file === 'string' && file ? { file: `artifacts/${file}` } : {}) } }),
  },
  {
    path: '/analytics',
    redirect: ({ query: { tab, ...query } }) => ({
      path: '/settings', query: { ...query, tab: 'analytics', ...(tab === 'time' || tab === 'timing' ? { view: 'time' } : {}) },
    }),
  },
  { path: '/routines', redirect: { path: '/schedule', query: { tab: 'routines' } } },
  { path: '/:pathMatch(.*)*', component: () => import('./shell/UnknownPage.vue'), meta: { unknown: true } },
];
