import type { LocationQuery } from 'vue-router';

/**
 * The page to go on to after a sign-in, from ?return=. Anybody can write the
 * link, so an address that is not one of this server becomes the first page.
 */
export function returnTo(query: LocationQuery): string {
  const page = typeof query.return === 'string' ? query.return : '';
  return /^\/(?![/\\])/.test(page) ? page : '/';
}
