// The issues on GitHub that a task can begin with.
import { ApiError } from '../api/client';
import type { IssueNote, TaskAbout } from '../api/types.gen';

const UNCONNECTED = new Set(['github_no_app', 'github_not_connected', 'github_connection_ended']);
/** Whether GitHub was not asked because the person has not connected it. */
export const notConnected = (e: unknown) => e instanceof ApiError && UNCONNECTED.has(e.code);

/** "acme/app", for the address of its page. */
const repositoryAt = (page: string) => page.split('/').slice(-2).join('/');

/** Whether an issue is one of the repositories that have these pages. */
export const isAt = (url: string, pages: string[]) => pages.some((page) => url.toLowerCase().startsWith(`${page.toLowerCase()}/issues/`));

/** What an issue is called: its number, with the repository where there could be another. */
export function issueName(repository: string, number: number | string, url: string, pages: string[]): string {
  return pages.length === 1 && isAt(url, pages) ? `#${number}` : `${repository}#${number}`;
}
export const aboutName = (about: TaskAbout, pages: string[]) => issueName(about.source, about.id, about.url, pages);

const ADDRESS = /^(https?:\/\/[^/\s]+)(\/[\w.-]+\/[\w.-]+)\/issues\/([1-9]\d*)(?:[/?#]\S*)?$/;

/** The address of the page of an issue, when a text is one on the GitHub of these pages, or ''. */
export function addressIn(text: string, pages: string[]): string {
  const [, host, repository, number] = ADDRESS.exec(text.trim()) ?? [];
  return host && pages.some((page) => new URL(page).origin === host.toLowerCase()) ? `${host}${repository}/issues/${number}` : '';
}

/** One that can be chosen. Its key is the address of its page. */
export interface Choice {
  key: string;
  name: string;
  title: string;
  /** What is known about it, unless the person has named one that is not in the list. */
  note?: IssueNote;
}

/** The issues that the words are about, and those that they name by an address or a number. */
export function choices(issues: IssueNote[], words: string, pages: string[]): Choice[] {
  const listed = issues.map((note): Choice => ({ key: note.url, name: issueName(note.repository, note.number, note.url, pages), title: note.title, note }));
  const named = (url: string): Choice => {
    const page = url.replace(/\/issues\/\d+$/, '');
    return listed.find((c) => c.key === url) ?? { key: url, name: issueName(repositoryAt(page), url.split('/').at(-1)!, url, pages), title: 'By its number' };
  };
  const address = addressIn(words, pages);
  if (address) return [named(address)];
  const number = /^\s*#?([1-9]\d*)\s*$/.exec(words)?.[1];
  const wanted = words.toLowerCase().split(/\s+/).filter(Boolean);
  const found = listed.filter((c) => {
    const text = `${c.title} ${c.name} ${c.note!.author}`.toLowerCase();
    return wanted.every((w) => text.includes(w));
  });
  if (!number) return found;
  const exact = pages.map((page) => named(`${page}/issues/${number}`));
  return [...exact, ...found.filter((c) => !exact.some((e) => e.key === c.key))];
}
