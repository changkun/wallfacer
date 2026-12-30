import type { RouteRecordRaw } from 'vue-router';
import { t } from '../i18n';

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
  { path: '/signin', component: () => import('./SignInPage.vue'), meta: { title: t('Sign in'), signedOut: true } },
  { path: '/account', component: () => import('./AccountPage.vue'), meta: { title: t('Account') } },
  { path: '/o/:org', component: () => import('./OrganizationPage.vue'), meta: { title: t('Organization') } },
  { path: '/invite/:secret', component: () => import('./InvitationPage.vue'), meta: { title: t('Invitation') } },
  { path: '/connect', component: () => import('./ConnectPage.vue'), meta: { title: t('Connect computer') } },
  { path: '/:pathMatch(.*)*', component: () => import('./MissingPage.vue'), meta: { title: t('Not found', { as: 'page' }) } },
];
