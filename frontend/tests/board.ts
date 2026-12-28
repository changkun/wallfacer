// A board that a team shares, as its server tells it.
import type { BoardEntry, BoardTaskDetail as Detail } from '../src/api/types.gen';
import type { BoardPerson, BoardTask, SharedBoardView } from '../src/api/types';

export const NOW = Date.now();
export const hoursAgo = (hours: number) => new Date(NOW - hours * 3_600_000).toISOString();

export const aPerson = (id: string, more: Partial<BoardPerson> = {}): BoardPerson => ({ id, name: id[0].toUpperCase() + id.slice(1), sees: true, ...more });

/** A task that Bo has written and nobody has, unless more says something else. Its ID is its title. */
export const aBoardTask = (title: string, more: Partial<BoardTask> = {}): BoardTask => ({
  id: title, title, reporter: 'bo', owner: '', carried: '', asked: '', asked_by: '', project: '', tags: [], needs: [], status: 'backlog', since: hoursAgo(1),
  needs_person: false, pulls: [], position: 0, version: 1, changed_by: 'bo', messages: 0, last_by: '', has_work: false, ...more,
});

/** Who may do what, as every server says it (internal/teamboard/rights.go). */
const RIGHTS: SharedBoardView['rights'] = {
  work: ['owner'], take: ['lead', 'holder'], answer: ['asked', 'asker'], withdraw: ['reporter', 'lead', 'holder'],
  unshare: ['author', 'lead', 'holder'], project: ['lead', 'holder'], board: ['holder'],
};

/** The board "app", which Bo has made and Ada looks at. */
export const aView = (tasks: BoardTask[] = [], more: Partial<Omit<SharedBoardView, 'board'>> & { board?: Partial<SharedBoardView['board']> } = {}): SharedBoardView => ({
  you: 'ada', people: [aPerson('ada'), aPerson('bo'), aPerson('chen')], revision: 1, notes_at: 0, whole: true, projects: [], tasks, rights: RIGHTS, ...more,
  board: { id: 'app', name: 'App', owner: 'bo', repositories: ['git.example.com/acme/app'], ...more.board },
});

export const anEntry = (what: BoardEntry['what'], person: string, hours: number, more: Partial<BoardEntry> = {}): BoardEntry => ({
  id: `${what} ${person} ${hours}`, what, person, at: hoursAgo(hours), ...more,
});

/** What the server says of one task when it is opened. */
export const aDetail = (task: BoardTask, more: Partial<Detail> = {}): Detail => ({
  ...task, entries: [anEntry('wrote', task.reporter, 5)], work: [],
  wrote: { title: '', text: `Do **${task.title}**`, criteria: '', project: task.project, tags: task.tags, needs: task.needs, files: [] }, ...more,
});
