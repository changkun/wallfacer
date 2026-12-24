import type { RouteRecordRaw } from 'vue-router';

const cloudRoutes: RouteRecordRaw[] = [
  { path: '/', component: () => import('./site/ProductPage.vue') },
  { path: '/install', component: () => import('./site/InstallPage.vue') },
  { path: '/dashboard', component: () => import('./board/BoardPage.vue') },
  { path: '/:pathMatch(.*)*', component: () => import('./site/NotFoundPage.vue') },
];

// needsWorkspace marks routes that render workspace-scoped data; App.vue
// shows the WorkspaceRequired prompt for these when no workspace is visible,
// so the board, plan/chat, agents, etc. stay consistent with /api/config's
// "no workspace" state. Settings and docs are workspace-independent.
export const localRoutes: RouteRecordRaw[] = [
  { path: '/', component: () => import('./board/BoardPage.vue'), meta: { needsWorkspace: true } },
  // The agent-graph surface is the single place to define agents AND compose
  // them into graphs (it embeds the agent editor). It supersedes both the old
  // Flows composer and the Agents page, so /agents, /workflows and /flows all
  // redirect here (e2e design: teardown of the legacy flow + agents surfaces).
  { path: '/agent-graph', component: () => import('./agents/AgentGraphPage.vue'), meta: { needsWorkspace: true } },
  { path: '/agents', redirect: '/agent-graph', meta: { needsWorkspace: true } },
  { path: '/workflows', redirect: '/agent-graph', meta: { needsWorkspace: true } },
  { path: '/flows', redirect: '/agent-graph', meta: { needsWorkspace: true } },
  { path: '/routines', component: () => import('./routines/RoutinesPage.vue'), meta: { needsWorkspace: true } },
  { path: '/analytics', component: () => import('./analytics/AnalyticsPage.vue'), meta: { needsWorkspace: true } },
  // /chat is the dedicated chat surface; /plan is the spec-mode page (kept as
  // "Plan" in the UI for non-technical friendliness — the route is unchanged).
  { path: '/chat', component: () => import('./chat/ChatPage.vue'), meta: { needsWorkspace: true } },
  { path: '/plan', component: () => import('./plan/PlanPage.vue'), meta: { needsWorkspace: true } },
  { path: '/whiteboard', component: () => import('./whiteboard/WhiteboardPage.vue'), meta: { needsWorkspace: true } },
  // Static artifacts gallery: lists and previews self-contained HTML under
  // <workspace>/artifacts/, served by the /artifact/<path> route.
  { path: '/artifacts', component: () => import('./artifacts/ArtifactsView.vue'), meta: { needsWorkspace: true } },
  // The pipeline graph surface, renamed "Mission Control" in the UI; the
  // MapPage.vue component keeps its filename to avoid churn. /map redirects.
  { path: '/mission', component: () => import('./mission/MapPage.vue'), meta: { needsWorkspace: true } },
  { path: '/map', redirect: '/mission', meta: { needsWorkspace: true } },
  { path: '/settings', component: () => import('./settings/SettingsPage.vue') },
  { path: '/docs', component: () => import('./docs/LocalDocsPage.vue') },
  { path: '/docs/:slug(.*)', component: () => import('./docs/LocalDocsPage.vue') },
];

function readMode(): 'local' | 'cloud' {
  if (typeof window !== 'undefined' && window.__WALLFACER__) {
    return window.__WALLFACER__.mode || 'cloud';
  }
  return 'cloud';
}

export const routes: RouteRecordRaw[] = readMode() === 'local' ? localRoutes : cloudRoutes;
