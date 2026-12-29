// What a card of the board says about its task, and what can be done from it. The card and
// the line of a list draw the same.
//
// A card adds to its column and does not repeat it: the notes say what the column does not,
// the button is the next step, and everything else that can be done is in the menu.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { Task } from '../api/types';
import { ago, cost, dateTime, duration, instant } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { standing, waitsForHost } from '../landing/line';
import { useWay } from '../landing/way';
import { plainText } from '../lib/plainText';
import { steady } from '../lib/steady';
import { useNow } from '../lib/useNow';
import { logoOf, modelName, modelOfTask } from '../models/models';
import { leastOf, usePreviews } from '../preview/previews';
import { useProjectsStore } from '../projects/projects';
import { useRulesStore } from '../rules/rules';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { mainActionFor, useTaskActions, type TaskAction } from '../task/actions';
import { usedOf } from '../task/budget';
import { taskName, useDependencies } from '../task/dependencies';
import { nameOf, titleOf } from '../team/board';
import { teamNotes } from '../team/here';
import { useTeamStore } from '../team/team';
import { notesOf, underState, type Note } from '../task/notes';
import { takenBackBy } from '../task/takeBack';
import { matches, type ShortcutId } from '../ui/shortcuts';
import { useBoardStore } from './board';
import { moveFocus } from './cardFocus';
import { COLUMN_OF, saidByColumn, SINCE } from './columns';
import type { Facts } from './facts';
import { cardTags } from './tagBadge';

export interface TaskCardProps extends Facts {
  task: Task;
  /** One line of a list, and not a card. */
  row?: boolean;
  /** It stands in the column of its state. */
  inColumn?: boolean;
}

export function useTaskCard(props: TaskCardProps) {
  const tasks = useTaskStore();
  const workspace = useOpenWorkspaceStore();
  const board = useBoardStore();
  const ui = useUiStore();
  const previews = usePreviews();
  const actions = useTaskActions();
  const team = useTeamStore();
  const rules = useRulesStore();
  const projects = useProjectsStore();
  const waitsFor = useDependencies();
  const now = useNow();
  const way = useWay();
  const config = useConfigStore();
  const { shows } = board;

  const status = computed(() => TASK_STATUS[props.task.status]);
  /** Whether the card says how the task stands, and not its column. */
  const marked = computed(() => !props.inColumn || !saidByColumn(props.task.status));

  const name = computed(() => taskName(props.task));
  const naming = computed(() => !props.task.title && !!props.task.title_generating);

  // Archived tasks are not on the board, but a task may wait for one.
  watch(() => (props.task.status === 'backlog' ? props.task.depends_on ?? [] : []), (ids) => {
    for (const id of ids) tasks.load(id).catch(() => { /* It stays unknown, and starting asks again. */ });
  }, { immediate: true });
  const all = steady<Note[]>(() => [
    ...teamNotes(props.task, team, now.value),
    ...(props.task.status === 'committing' ? [standing(props.task)] : []),
    // In the line, its place there is what holds it up.
    ...notesOf(props.task, {
      now: now.value, dependencies: waitsFor(props.task), way: way(props.task), takenBack: takenBackBy(props.task, tasks.takingBack),
      pull: props.task.status === 'committing' ? undefined : props.pull, look: props.look, turnsAlone: workspace.state?.workspace.turns_alone,
      implement: workspace.state?.automation.autoimplement, idleBy: rules.against('autoimplement'),
    }),
  ]);
  // One of them is read, four are not: the first is why the task needs somebody, and the open task has the others.
  const every = computed(() => shows('notes'));
  const notes = computed(() => underState(all.value, props.task.status).slice(0, every.value ? undefined : 1));
  // A pull request may be behind, unless its repository wants it otherwise, and then it says so itself.
  const late = computed(() => (!every.value && notes.value.length || waitsForHost(props.task) ? 0 : props.behind ?? 0));

  /** Who wrote it, when that is somebody else. */
  const reporter = computed(() => {
    const view = team.board?.view;
    const wrote = props.task.shared && team.find(props.task.shared.id)?.reporter;
    return view && wrote && wrote !== view.you ? { name: nameOf(view, wrote), title: `Created by ${titleOf(view, wrote)}` } : null;
  });

  const running = computed(() => previews.of(props.task.id));
  const app = computed(() => (running.value && (every.value || !(notes.value.length || late.value)) ? leastOf(running.value) : undefined));

  /** What its agent does now, and for how long the task has been at it. */
  const live = computed(() => {
    const { status, steps, is_test_run, started_at, updated_at } = props.task;
    if (status !== 'in_progress') return '';
    const step = steps?.findLast((s) => !s.outcome);
    const from = instant(started_at ?? updated_at);
    return [step?.name || (is_test_run ? 'Testing' : 'Implementing'), duration(Math.max(0, now.value - from))].join(' · ');
  });
  const model = steady(() => {
    if (!shows('model')) return undefined;
    const chosen = modelOfTask(config.server, props.task);
    return chosen ? { logo: logoOf(config.server, chosen), name: modelName(config.server, chosen) } : undefined;
  });

  const text = computed(() => {
    const { status, result, prompt, title } = props.task;
    const answered = status === 'waiting' || status === 'failed' || status === 'done';
    if (answered && result) return plainText(result);
    // Without a title, the first line stands in its place.
    return plainText(title ? prompt : prompt.trim().split('\n').slice(1).join('\n'));
  });
  /** Also where the filter has found something in it that the title does not have. */
  const excerpt = computed(() => (shows('text') || board.asked.words.some((w) => !name.value.toLowerCase().includes(w.toLowerCase())) ? text.value : ''));
  const tags = computed(() => (!shows('tags') ? [] : cardTags(props.task.tags ?? [], board.view.order === 'impact' && props.task.status === 'backlog')));

  const project = computed(() => (shows('project') ? projects.nameBeside(props.task.project) : ''));
  const spec = computed(() => (shows('spec') ? props.task.spec_source_path?.split('/').at(-1)?.replace(/\.md$/, '') ?? '' : ''));

  const since = computed(() => {
    const { status, created_at, updated_at, started_at } = props.task;
    const column = COLUMN_OF[status];
    return { at: column === 'backlog' ? created_at : column === 'progress' ? started_at ?? updated_at : updated_at, what: SINCE[column] };
  });
  // A task at work says for how long, and not since when.
  const age = steady(() => (shows('time') && !live.value ? { text: ago(since.value.at, now.value), title: `${since.value.what} ${dateTime(since.value.at)}` } : null));
  const size = computed(() => (shows('size') ? props.size : undefined));

  const spent = computed(() => (shows('cost') && !exceeded.value.some((p) => p.of === 'cost') && props.task.usage.cost_usd ? cost(props.task.usage.cost_usd) : ''));
  // A budget is on the card once it is used up. The open task shows it from the beginning.
  const exceeded = computed(() => (['in_progress', 'waiting', 'failed'].includes(props.task.status) ? usedOf(props.task).filter((p) => p.over) : []));

  const over = computed(() => props.task.status === 'done' || props.task.status === 'cancelled');
  const main = computed(() => {
    const id = mainActionFor(props.task);
    return id && { id, ...actions.named(props.task, id) };
  });
  const offered = steady(() => actions.offered(props.task));
  // A task that is over needs no next step; running it again is in the menu.
  const menu = computed(() => actions.menu(props.task, offered.value.filter((a) => a !== main.value?.id)));

  const KEYS: [ShortcutId, TaskAction[]][] = [
    ['cardStart', ['start']], ['cardPlan', ['plan']], ['cardDone', ['done']], ['cardTest', ['test']], ['cardRetry', ['resume', 'retry']],
  ];
  function onKeydown(e: KeyboardEvent) {
    const link = e.target as HTMLElement;
    // The buttons, the tags and the menu use the keys themselves.
    if (!link.matches('[data-card-link]')) return;
    const wanted = KEYS.find(([id]) => matches(id, e))?.[1].find((a) => offered.value.includes(a));
    if (wanted) void actions.run(props.task, wanted);
    else if (e.key === ' ') link.click();
    else if (e.metaKey || e.ctrlKey || e.altKey || !moveFocus(link, e.key)) return;
    e.preventDefault();
  }

  // A task that has just come from a spec is shown once.
  const fresh = ref(ui.dispatchedIds.has(props.task.id));
  let calm: ReturnType<typeof setTimeout> | undefined;
  onMounted(() => {
    if (fresh.value) calm = setTimeout(() => { fresh.value = false; ui.consumeDispatched(props.task.id); }, 1500);
  });
  onBeforeUnmount(() => clearTimeout(calm));

  return { board, actions, name, naming, status, marked, notes, late, reporter, app, live, model, excerpt, tags, project, spec, size, age, spent, exceeded, over, main, menu, onKeydown, fresh };
}
