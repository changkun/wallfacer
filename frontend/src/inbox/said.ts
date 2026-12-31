// What the server says of a thing in the Inbox and in a notice, in the language of the console. Fixed
// sentences are looked up. Those with a name in them are told by how they are built, so that the name
// stands in its place in each language.
import { fromServer, t, tn } from '../i18n';

type Built = readonly [is: RegExp, said: (...names: string[]) => string];

const TITLES: readonly Built[] = [
  [/^(.+) fails in (.+)$/, (branch, name) => t('{0} fails in {1}', branch, name)],
  [/^(.+) of (.+) was not released$/, (version, name) => t('{0} of {1} was not released', version, name)],
  [/^Deployment to (.+)$/, (place) => t('Deployment to {0}', place)],
  [/^Hooks to allow in (.+)$/, (name) => t('Hooks to allow in {0}', name)],
  [/^Merging is paused in (.+)$/, (name) => t('Merging is paused in {0}', name)],
  [/^(\S+) is down$/, (address) => t('{0} is down', address)],
  [/^(v?\d\S*) of (.+)$/, (version, name) => t('{0} of {1}', { as: 'branch' }, version, name)],
  [/^(\d+) things wait for you$/, (n) => tn(Number(n), '{0} thing waits for you', '{0} things wait for you')],
  [/^(\d+) new errors? in production$/, (n) => tn(Number(n), '{0} new error in production', '{0} new errors in production')],
  [/^Daily summary$/, () => t('Daily summary')],
  [/^The daily backup failed$/, () => t('The daily backup failed')],
  [/^Slack no longer takes messages$/, () => t('Slack no longer takes messages')],
];

const REASONS: readonly Built[] = [
  [/^Since “(.+)”$/, (work) => t('Since “{0}”', work)],
  [/^Conflicts with (\S+)$/, (branch) => t('Conflicts with {0}', branch)],
  [/^Behind (\S+)$/, (branch) => t('Behind {0}', branch)],
  [/^Back after the fix in (\S+)$/, (version) => t('Back after the fix in {0}', version)],
  [/^(\d+) proposals?$/, (n) => tn(Number(n), '{0} proposal', '{0} proposals')],
  [/^Local and remote (\S+) have diverged$/, (branch) => t('Local and remote {0} have diverged', branch)],
  [/^The hooks of ([^:]+) are not allowed yet$/, (name) => t('The hooks of {0} are not allowed yet', name)],
  [/^“(.+)” is waiting for them$/, (task) => t('“{0}” is waiting for them', task)],
  [/^“([^”]+)” failed$/, (hook) => t('“{0}” failed', hook)],
  [/^“([^”]+)” was interrupted$/, (hook) => t('“{0}” was interrupted', hook)],
  [/^“([^”]+)” could not run$/, (hook) => t('“{0}” could not run', hook)],
  [/^The task had (\d+) turns without you$/, (n) => tn(Number(n), 'The task had {0} turn without you', 'The task had {0} turns without you')],
  [/^(\d+) parts of the task are not finished$/, (n) => tn(Number(n), '{0} part of the task is not finished', '{0} parts of the task are not finished')],
  [/^([^:]+) asked you to take it$/, (who) => t('{0} asked you to take it', who)],
  [/^([^:]+) completed it$/, (who) => t('{0} completed it', who)],
  [/^([^:]+) commented on it$/, (who) => t('{0} commented on it', who)],
  [/^([^:]+) edited the task\. It does not start automatically$/, (who) => t('{0} edited the task. It does not start automatically', who)],
  [/^Returned (\d+ .+)$/, (answer) => t('Returned {0}', answer)],
  [/^Not reachable from this computer: (.+)$/, (why) => t('Not reachable from this computer: {0}', fromServer(why))],
  // What an issue or an error is that is no task yet, and what a task was created from.
  [/^GitHub issue #(\d+)$/, (n) => t('GitHub issue #{0}', n)],
  [/^Linear issue (\S+)$/, (name) => t('Linear issue {0}', name)],
  [/^Task created from GitHub issue #(\d+)$/, (n) => t('Task created from GitHub issue #{0}', n)],
  [/^Task created from Linear issue (\S+)$/, (name) => t('Task created from Linear issue {0}', name)],
  [/^Task created from an error in production$/, () => t('Task created from an error in production')],
  // What there is on a day.
  [/^(\d+) things? waits? for you$/, (n) => tn(Number(n), '{0} thing waits for you', '{0} things wait for you')],
  [/^(\d+) tasks? merged since yesterday$/, (n) => tn(Number(n), '{0} task merged since yesterday', '{0} tasks merged since yesterday')],
  [/^(\d+) events?$/, (n) => tn(Number(n), '{0} event', '{0} events')],
  [/^1 event at (\d\d:\d\d)$/, (clock) => t('1 event at {0}', clock)],
  [/^(\d+) events, the next at (\d\d:\d\d)$/, (n, clock) => t('{0} events, the next at {1}', n, clock)],
  // When an event begins.
  [/^In (\d+) minutes?$/, (n) => tn(Number(n), 'In {0} minute', 'In {0} minutes')],
  [/^Began (\d+) minutes? ago$/, (n) => tn(Number(n), 'Began {0} minute ago', 'Began {0} minutes ago')],
  [/^Began at (\d\d:\d\d)$/, (clock) => t('Began at {0}', clock)],
  [/^Today, (\d\d:\d\d)$/, (clock) => t('{0}, {1}', t('Today'), clock)],
  [/^Tomorrow, (\d\d:\d\d)$/, (clock) => t('{0}, {1}', t('Tomorrow'), clock)],
  [/^Now$/, () => t('Now')],
  [/^Summary ready, (\d+) proposals?$/, (n) => t('{0}, {1}', t('Summary ready'), tn(Number(n), '{0} proposal', '{0} proposals'))],
  [/^(.+) · (Brief ready|Brief failed|Open its note)$/, (when, what) => `${reasonIn(when)} · ${NOTE[what]}`],
];

/** What happened to the note of an event. */
const NOTE: Record<string, string> = { 'Brief ready': t('Brief ready'), 'Brief failed': t('Brief failed'), 'Open its note': t('Open its note') };

function builtIn(all: readonly Built[], text: string): string | undefined {
  for (const [is, said] of all) {
    const names = is.exec(text)?.slice(1);
    if (names) return said(...names);
  }
  return undefined;
}

/** The pages of what has a name that somebody wrote: a task, a pull request, a note or an event. */
const NAMED = /^\/(board\?|shipping\/review|notes\/|schedule)/;

export const titleOf = ({ title, path = '' }: { title: string; path?: string }) => (NAMED.test(path) && title !== 'Daily summary' ? title : builtIn(TITLES, title) ?? title);

/** The reasons have no full stop at their end, and some of the sentences have one where they are looked up. */
function known(text: string): string | undefined {
  const built = builtIn(REASONS, text);
  if (built) return built;
  const [whole, sentence] = [text, `${text}.`].map((each) => fromServer(each, { as: 'plain' }));
  if (whole !== text) return whole;
  return sentence! === `${text}.` ? undefined : sentence.replace(/。$/, '');
}
export const reasonIn = (text: string) => known(text) ?? text;

/** The text of a notice: why, and what to do then, before the name of the workspace. */
export function noticeText(text: string): string {
  const [, said, place] = /^(.*?)( · [^·]*)?$/s.exec(text) ?? ['', text, ''];
  const whole = place ? builtIn(REASONS, text) : known(text);
  if (whole) return whole;
  const parts = text.split(' · ').map((part) => builtIn(REASONS, part));
  if (parts.length > 1 && parts.every((part) => part !== undefined)) return parts.join(' · ');
  const between = said.lastIndexOf('. ');
  const all = between < 0 ? [] : [known(said.slice(0, between)), known(said.slice(between + 2))];
  if (all.length && all.every((part) => part !== undefined)) return `${t('{0}. {1}', ...all)}${place ?? ''}`;
  return `${reasonIn(said)}${place ?? ''}`;
}
