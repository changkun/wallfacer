// Where a link leads that goes out of the console. The project of the example is invented, but it is
// said to be in the repository of Wallfacer, so that a link to GitHub opens a page that exists: the
// list in which the pull request or the commit would be.

export const REPOSITORY = 'https://github.com/changkun/wallfacer';

const LISTS: [what: RegExp, list: string][] = [
  [/^\/pull\/\d+/, '/pulls'], [/^\/issues\/\d+/, '/issues'], [/^\/commit\/\w+/, '/commits/main'], [/^\/actions\/.+/, '/actions'], [/^\/releases\/.+/, '/releases'],
];
/** Hosts that are kept for examples, and the part of a real one that is invented. */
const INVENTED = /^https?:\/\/((.+\.)?example(\.(com|org|net))?(?=[:/]|$)|linear\.app\/agentlog\b)/;

/** The page that a link opens, or '' if the example has only made up its address. */
export function pageOutside(address: string): string {
  if (INVENTED.test(address)) return '';
  if (!address.startsWith(`${REPOSITORY}/`)) return address;
  const path = address.slice(REPOSITORY.length);
  const list = LISTS.find(([what]) => what.test(path))?.[1];
  return list ? REPOSITORY + list : address;
}
