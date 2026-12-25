import type { RouteRecordRaw } from 'vue-router';

declare module 'vue-router' {
  interface RouteMeta {
    /** What the tab of the browser says. */
    title?: string;
    /** The page is for people who are not signed in. */
    signedOut?: boolean;
  }
}

export const routes: RouteRecordRaw[] = [
  { path: '/', component: () => import('./HomePage.vue') },
  { path: '/signin', component: () => import('./SignInPage.vue'), meta: { title: 'Sign in', signedOut: true } },
  { path: '/account', component: () => import('./AccountPage.vue'), meta: { title: 'Account' } },
  { path: '/o/:org', component: () => import('./OrganizationPage.vue'), meta: { title: 'Organization' } },
  { path: '/invite/:secret', component: () => import('./InvitationPage.vue'), meta: { title: 'Invitation' } },
  { path: '/connect', component: () => import('./ConnectPage.vue'), meta: { title: 'Connect a computer' } },
  { path: '/:pathMatch(.*)*', component: () => import('./MissingPage.vue'), meta: { title: 'Page not found' } },
];
