import type { RouteRecordRaw } from 'vue-router';
import { isLocal } from './lib/mode';
import { homeRoute } from './shell/home';

declare module 'vue-router' {
  interface RouteMeta {
    /** The page shows a workspace, and the first-run page stands in for it while there is none. */
    needsWorkspace?: boolean;
    /** No page has this address. */
    unknown?: boolean;
  }
}

const cloudRoutes: RouteRecordRaw[] = [
  { path: '/', component: () => import('./site/ProductPage.vue') },
  { path: '/install', component: () => import('./site/InstallPage.vue') },
  { path: '/dashboard', component: () => import('./board/BoardPage.vue') },
  { path: '/:pathMatch(.*)*', component: () => import('./site/NotFoundPage.vue') },
];

const needsWorkspace = { needsWorkspace: true };

export const localRoutes: RouteRecordRaw[] = [
  { path: '/', redirect: homeRoute },
  { path: '/board', component: () => import('./board/BoardPage.vue'), meta: needsWorkspace },
  { path: '/chat', component: () => import('./chat/ChatPage.vue'), meta: needsWorkspace },
  { path: '/plan', component: () => import('./plan/PlanPage.vue'), meta: needsWorkspace },
  { path: '/whiteboard', component: () => import('./whiteboard/WhiteboardPage.vue'), meta: needsWorkspace },
  { path: '/artifacts', component: () => import('./artifacts/ArtifactsView.vue'), meta: needsWorkspace },
  { path: '/agent-graph', component: () => import('./agents/AgentGraphPage.vue'), meta: needsWorkspace },
  { path: '/routines', component: () => import('./routines/RoutinesPage.vue'), meta: needsWorkspace },
  { path: '/mission', component: () => import('./mission/MapPage.vue'), meta: needsWorkspace },
  { path: '/analytics', component: () => import('./analytics/AnalyticsPage.vue'), meta: needsWorkspace },
  { path: '/settings', component: () => import('./settings/SettingsPage.vue') },
  { path: '/docs/:slug(.*)?', component: () => import('./docs/LocalDocsPage.vue') },
  // Addresses these pages had before.
  { path: '/agents', redirect: '/agent-graph' },
  { path: '/workflows', redirect: '/agent-graph' },
  { path: '/flows', redirect: '/agent-graph' },
  { path: '/map', redirect: '/mission' },
  { path: '/:pathMatch(.*)*', component: () => import('./shell/UnknownPage.vue'), meta: { unknown: true } },
];

export const routes: RouteRecordRaw[] = isLocal ? localRoutes : cloudRoutes;
