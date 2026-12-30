// Where the bare address "/" leads: to the page the person left last. The first
// time that is the page of the first project, on which somebody can begin without knowing
// anything else. An address with a task in it was the board's own until it got
// /board, and links of that form are still around, so it leads there; the
// oldest links carry the task or the spec behind a "#".
import type { RouteLocationNormalized, RouteLocationRaw } from 'vue-router';
import { BOARD, projectLink, specLink, taskLink } from '../lib/links';
import { getStored, setStored } from '../lib/storage';

const KEY = 'wallfacer-last-route';
const BEGINNING = projectLink('').path;
const TASK_ID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;

export function rememberRoute(to: RouteLocationNormalized) {
  if (to.matched.length > 0 && !to.meta.unknown && !to.meta.alone) setStored(KEY, to.fullPath);
}

function fromHash(hash: string): RouteLocationRaw | null {
  const target = hash.replace(/^#/, '');
  // A redirect keeps the hash unless it gets another one.
  if (TASK_ID.test(target)) return { ...taskLink(target), hash: '' };
  if (target.startsWith('plan/')) return { ...specLink(target.slice('plan/'.length)), hash: '' };
  return target === 'plan' ? { path: '/plan', hash: '' } : null;
}

export function homeRoute(to: Pick<RouteLocationNormalized, 'query' | 'hash'>): RouteLocationRaw {
  const old = fromHash(to.hash);
  if (old) return old;
  const { ws, auth_error, ...rest } = to.query;
  if (Object.keys(rest).length > 0) return { path: BOARD, query: to.query };

  const last = new URL(getStored(KEY) || BEGINNING, 'http://console');
  if (last.pathname === '/') last.pathname = BEGINNING;
  const query = Object.fromEntries(last.searchParams);
  // A link that names a workspace wins over the one the last page was in, and useAccount says why a sign-in failed.
  return { path: last.pathname, query: { ...query, ...(ws && { ws }), ...(auth_error && { auth_error }) }, hash: last.hash };
}
