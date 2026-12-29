// The tasks and the routines in the search. The browser has those of the board;
// the archived ones come from the server when a text is typed.
import { computed, type Ref } from 'vue';
import { useRouter } from 'vue-router';
import type { Task } from '../api/types';
import { orderTags } from '../board/tagBadge';
import { ago, instant } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { IN_TEXT, nameScore } from '../lib/nameScore';
import { plainText } from '../lib/plainText';
import { nextRun, timesText } from '../routines/schedule';
import { useRulesStore } from '../rules/rules';
import { useTaskStore } from '../stores/tasks';
import { STEPS, actionsFor, useTaskActions } from '../task/actions';
import { taskName } from '../task/dependencies';
import { excerpt, find, type PaletteAction, type PaletteRow, type PaletteSource } from './palette';
import type { FoundTask } from './useServerSearch';

const isRoutine = (task: Task) => task.kind === 'routine';
const changed = (task: Task) => task.updated_at || task.created_at;

/** The state of a task, drawn in place of an icon; a routine and an archived task keep theirs. */
export const stateOf = (task: Task): PaletteRow['state'] => (task.archived || isRoutine(task) ? undefined : TASK_STATUS[task.status].glyph);

/**
 * The server sends its snippet as HTML, in which only characters are escaped. It is cut out of a
 * Markdown text, so of two marks around a word there may be one.
 */
const fromHtml = (html: string) => plainText(new DOMParser().parseFromString(html, 'text/html').body.textContent).replace(/`|\*\*/g, '');

/** What can be found in a task beside its name. It is read again for each letter that is typed. */
const texts = new WeakMap<Task, string[]>();
function inside(task: Task): string[] {
  if (!texts.has(task)) texts.set(task, [plainText(task.prompt), task.id.slice(0, 8)]);
  return texts.get(task)!;
}

export function usePaletteTasks(foundByServer: Ref<FoundTask[]>, now: number) {
  const router = useRouter();
  const store = useTaskStore();
  const actions = useTaskActions();
  const rules = useRulesStore();

  const newest = computed(() => [...store.tasks].sort((a, b) => instant(changed(b)) - instant(changed(a))));
  const tasks = computed(() => newest.value.filter((t) => !isRoutine(t)));
  const routines = computed(() => newest.value.filter(isRoutine));

  function context(task: Task): string {
    if (task.archived) return `Archived · ${ago(changed(task), now)}`;
    if (isRoutine(task)) return `${timesText(task)} · ${nextRun(task, now, rules.against('autoimplement'))}`;
    return `${TASK_STATUS[task.status].label} · ${ago(changed(task), now)}`;
  }

  function more(task: Task): PaletteAction[] {
    const steps = actionsFor(task).filter((id) => STEPS.has(id) || id === 'sync')
      .map((id) => {
        const { label, icon, title } = actions.named(task, id);
        return { id, label, icon, hint: title, run: () => actions.run(task, id) };
      });
    if (task.status === 'backlog') return steps;
    const open = (tab: string) => () => router.push(taskLink(task.id, tab));
    return [
      ...steps,
      { id: 'changes', label: 'Changes', icon: 'branch', separated: true, run: open('changes') },
      { id: 'activity', label: 'Activity', icon: 'history', run: open('activity') },
    ];
  }

  const row = (task: Task, snippet?: string): PaletteRow => ({
    id: `task-${task.id}`, title: taskName(task), icon: isRoutine(task) ? 'routines' : 'board',
    state: stateOf(task), context: context(task), snippet, more: more(task), run: () => router.push(taskLink(task.id)),
  });

  function rowHere(task: Task, query: string): PaletteRow {
    return row(task, nameScore(taskName(task), query) > IN_TEXT ? undefined : excerpt(inside(task), query));
  }
  function rowOfServer(task: FoundTask, query: string): PaletteRow {
    // Tags are stored in a form that is not for reading.
    if (task.matched_field === 'tags') return row(task, orderTags(task.tags ?? []).map((t) => t.label).join(', '));
    if (task.matched_field === 'title' || !task.snippet) return row(task);
    const text = fromHtml(task.snippet);
    return row(task, excerpt([text], query) ?? text);
  }

  function rows(own: Task[], query: string, limit: number, belongs: (task: Task) => boolean): PaletteRow[] {
    if (!query) return own.slice(0, limit).map((t) => row(t));
    const here = find(own, query, limit, (t) => ({ name: taskName(t), text: inside(t) }));
    const shown = new Set(here.map((t) => t.id));
    const others = foundByServer.value.filter((t) => belongs(t) && !shown.has(t.id)).slice(0, limit);
    return [...here.map((t) => rowHere(t, query)), ...others.map((t) => rowOfServer(t, query))];
  }

  const loading = () => !store.loaded && !store.error;
  const error = () => (store.loaded ? '' : store.error);
  const taskSource: PaletteSource = {
    id: 'tasks', label: 'Tasks', none: 'No tasks yet.',
    rows: (query, limit) => rows(tasks.value, query, limit, (t) => !isRoutine(t)), total: () => tasks.value.length, loading, error,
  };
  const routineSource: PaletteSource = {
    id: 'routines', label: 'Routines', none: 'No routines yet.',
    rows: (query, limit) => rows(routines.value, query, limit, isRoutine), total: () => routines.value.length, loading, error,
  };
  return { taskSource, routineSource, tasks, row, changed };
}
