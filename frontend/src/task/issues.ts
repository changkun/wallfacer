// The issues that a task can begin with, on GitHub and in Linear.
import type { TaskRecord, WorkspaceState } from '../api/types';
import type { IssueList, IssueNote, TaskAbout, UnreadIssues } from '../api/types.gen';
import { fromServer, t } from '../i18n';
import { sentences } from '../lib/format';
import { TRACKER } from '../lib/labels';

/** Where the open workspace can have issues: on the pages of its repositories, and in Linear. */
export interface Places {
  pages: string[];
  linear: boolean;
}
export const placesOf = (state: WorkspaceState | null): Places => ({ pages: state?.github ?? [], linear: !!state?.linear });

/** Whether an issue is one of the repositories that have these pages. */
const isAt = (url: string, pages: string[]) => pages.some((page) => url.toLowerCase().startsWith(`${page.toLowerCase()}/issues/`));

/** Whether an issue can be closed when work lands: GitHub needs a commit in the repository that has it. */
export const isClosable = (about: TaskAbout, { pages }: Places) => about.tracker === 'linear' || isAt(about.url, pages);

/** What an issue is called: its number, with the repository where there could be another, or its name in Linear. */
export function issueName({ tracker, source, id, url }: Pick<TaskAbout, 'tracker' | 'source' | 'id' | 'url'>, { pages }: Places): string {
  if (tracker === 'linear') return id;
  return pages.length === 1 && isAt(url, pages) ? `#${id}` : `${source}#${id}`;
}

/** What a task is for in a word: the number of its issue, or that it is an error in production. */
export const originName = (about: TaskAbout, places: Places) => (about.kind === 'issue' ? issueName(about, places) : t('Production error'));

/** The same with its title, which says enough of an error. */
export const originTitle = (about: TaskAbout, places: Places) => (about.kind === 'issue' ? `${issueName(about, places)} ${about.title}` : about.title);

/** What becomes of the issue of a task when its work lands, or has become of it, or ''. */
export function issueOutcome({ about, issue_outcome: outcome, status }: Pick<TaskRecord, 'about' | 'issue_outcome' | 'status'>): string {
  if (outcome?.problem) return sentences(t('Stays open.'), fromServer(outcome.problem));
  if (!about?.closes || status === 'cancelled') return '';
  return outcome ? t('Closed') : t('Closes when merged into the default branch');
}

const ON_GITHUB = /^(https?:\/\/[^/\s]+)(\/[\w.-]+\/[\w.-]+)\/issues\/([1-9]\d*)(?:[/?#]\S*)?$/;
const IN_LINEAR = /^(https:\/\/linear\.app\/[\w-]+\/issue\/)(\w*[a-z]\w*-[1-9]\d*)(?:[/?#]\S*)?$/i;

/** The address of the page of an issue, when a text is one in these places, or ''. */
export function addressIn(text: string, { pages, linear }: Places): string {
  const [, before, name] = IN_LINEAR.exec(text.trim()) ?? [];
  if (name) return linear ? before + name.toUpperCase() : '';
  const [, host, repository, number] = ON_GITHUB.exec(text.trim()) ?? [];
  return host && pages.some((page) => new URL(page).origin === host.toLowerCase()) ? `${host}${repository}/issues/${number}` : '';
}

/** One that can be chosen. */
export interface Choice {
  /** Its address, or its name when it is in Linear. */
  key: string;
  name: string;
  title: string;
  /** What is known about it, unless the person has named one that is not in the list. */
  note?: IssueNote;
}

/** What the server is asked for the issue at an address, or of a name such as ENG-123. */
export const issueQuery = (key: string) => (key.includes('://') ? { url: key } : { name: key });

/** The issue on the page at an address. */
function choiceAt(address: string, title: string, places: Places): Choice {
  const parts = address.split('/');
  const id = parts.at(-1)!;
  const issue = { tracker: IN_LINEAR.test(address) ? 'linear' as const : 'github' as const, source: parts.slice(-4, -2).join('/'), id, url: address };
  return { key: address, name: issueName(issue, places), title };
}

/** The issues that a word names by a number, which can be one in each repository, or by a name such as ENG-123. */
function choicesNamed(word: string, places: Places): Choice[] {
  const number = /^#?([1-9]\d*)$/.exec(word)?.[1];
  if (number) return places.pages.map((page) => choiceAt(`${page}/issues/${number}`, t('By number'), places));
  const name = word.toUpperCase();
  return places.linear && /^\w*[A-Z]\w*-[1-9]\d*$/.test(name) ? [{ key: name, name, title: t('By name') }] : [];
}

/** The issues that the words are about, and those that they name by an address, a number or a name. */
export function choices(issues: IssueNote[], words: string, places: Places): Choice[] {
  // Linear adds words to the address of a page, so its issues are asked for by their names.
  const listed = issues.map((note) => ({ key: note.tracker === 'linear' ? note.id : note.url, name: issueName(note, places), title: note.title, note }));
  const address = addressIn(words, places);
  if (address) return [listed.find((c) => `${c.note.url}/`.toLowerCase().startsWith(`${address}/`.toLowerCase())) ?? choiceAt(address, t('By link'), places)];

  const exact = choicesNamed(words.trim(), places).map((named) => listed.find((c) => c.key === named.key) ?? named);
  const wanted = words.toLowerCase().split(/\s+/).filter(Boolean);
  const found = listed.filter((c) => {
    const text = `${c.title} ${c.name} ${c.note.author}`.toLowerCase();
    return wanted.every((w) => text.includes(w)) && !exact.some((e) => e.key === c.key);
  });
  return [...exact, ...found];
}

/** What is missing in a list, and why. */
export function missing({ tracker, sources, message }: UnreadIssues): string {
  return sentences(t('Issues from {0} could not be loaded.', sources.length ? sources.join(t(', ')) : TRACKER[tracker]), fromServer(message));
}

/** Whether a tracker is connected that could have issues for the workspace. */
export const isAnyConnected = ({ unconnected }: IssueList, { pages, linear }: Places) =>
  (!!pages.length && !unconnected.includes('github')) || (linear && !unconnected.includes('linear'));
