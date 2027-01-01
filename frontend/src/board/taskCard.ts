// What a card of the board says about its task, and what can be done from it. The card and
// the line of a list draw the same.
//
// What it says is decided in facts.ts. The button is the next step, and everything else that can
// be done is in the menu.
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import type { Task } from '../api/types';
import { t } from '../i18n';
import { cost, dateTime, instant, linesOf, roughly, wholeMinutes } from '../lib/format';
import { standing, waitsForHost } from '../landing/line';
import { useWay } from '../landing/way';
import { plainText } from '../lib/plainText';
import { steady } from '../lib/steady';
import { useNow } from '../lib/useNow';
import { modelMark } from '../models/models';
import { leastOf, usePreviews } from '../preview/previews';
import { useProjectsStore } from '../projects/projects';
import { useRulesStore } from '../rules/rules';
import { useAgentsStore } from '../stores/agents';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { useTaskActions, type TaskAction } from '../task/actions';
import { taskName, useDependencies, useKnownDependencies } from '../task/dependencies';
import { nameOf, titleOf } from '../team/board';
import { teamNotes } from '../team/here';
import { useTeamStore } from '../team/team';
import { originName, placesOf } from '../task/issues';
import { notesOf, type Note } from '../task/notes';
import { usedInAll } from '../task/parts';
import { takenBackBy } from '../task/takeBack';
import { matches, type ShortcutId } from '../ui/shortcuts';
import { useBoardStore } from './board';
import { moveFocus } from './cardFocus';
import { COLUMN_OF, SINCE } from './columns';
import type { BranchFacts } from './branchFacts';
import { factsOf } from './facts';
import { cardTags } from './tagBadge';

export interface TaskCardProps extends BranchFacts {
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
  const agents = useAgentsStore();

  const name = computed(() => taskName(props.task));
  const naming = computed(() => !props.task.title && !!props.task.title_generating);

  useKnownDependencies(() => (props.task.status === 'backlog' ? props.task.depends_on ?? [] : []));
  const takenBack = computed(() => takenBackBy(props.task, tasks.takingBack));
  const all = steady<Note[]>(() => [
    ...teamNotes(props.task, team, now.value),
    ...(props.task.status === 'committing' ? [standing(props.task)] : []),
    // In the line, its place there is what holds it up.
    ...notesOf(props.task, {
      now: now.value, dependencies: waitsFor(props.task), way: way(props.task), takenBack: takenBack.value,
      pull: props.task.status === 'committing' ? undefined : props.pull, look: props.look, turnsAlone: workspace.state?.workspace.turns_alone,
      implement: workspace.state?.automation.autoimplement, idleBy: rules.against('autoimplement'),
    }),
  ]);
  const facts = steady(() => factsOf(props.task, { notes: all.value, size: props.size, action: agents.actions.get(props.task.id), takenBack: !!takenBack.value, large: board.large }));

  /** Who wrote it, when that is somebody else. */
  const reporter = computed(() => {
    const view = team.board?.view;
    const wrote = props.task.shared && team.find(props.task.shared.id)?.reporter;
    return view && wrote && wrote !== view.you ? { name: nameOf(view, wrote), title: t('Created by {0}', titleOf(view, wrote)) } : null;
  });

  // A pull request may be behind, unless its repository wants it otherwise, and then it says so itself.
  const late = computed(() => (board.large && !waitsForHost(props.task) ? props.behind ?? 0 : 0));

  const running = computed(() => previews.of(props.task.id));
  const app = computed(() => (running.value && (board.large || !facts.value.notes.length) ? leastOf(running.value) : undefined));

  /** What is done now and for how long, in whole minutes, so that the card is drawn only once in each. */
  const live = steady(() => {
    const { doing } = facts.value;
    return doing ? { ...doing, lasts: wholeMinutes(Math.max(0, now.value - instant(doing.since))) } : undefined;
  });
  /**
   * Whether the numbers of its pull requests stand beside how it stands. In a line that part can be
   * cut off, and where the changes of a finished task are is among its facts.
   */
  const pullsBeside = computed(() => !props.row && props.task.status !== 'done' && (!!live.value || facts.value.notes.length > 0));
  const model = steady(() => (board.tells('model') ? modelMark(config.server, props.task) : undefined));

  const text = computed(() => {
    const { status, result, prompt, title } = props.task;
    const answered = status === 'waiting' || status === 'failed' || status === 'done';
    if (answered && result) return plainText(result);
    // Without a title, the first line stands in its place.
    return plainText(title ? prompt : prompt.trim().split('\n').slice(1).join('\n'));
  });
  /** The filter has found something that the title does not have. */
  const foundBelow = computed(() => board.asked.words.some((w) => !name.value.toLowerCase().includes(w.toLowerCase())));
  const excerpt = computed(() => (board.large || foundBelow.value ? text.value : facts.value.words?.text ?? ''));
  const tags = computed(() => cardTags(props.task.tags ?? []).filter((t) => board.tellsTag(t.rawTag, props.task.tags ?? [])));

  /** The issue or the error that it is for. */
  const origin = computed(() => props.task.about && { ...props.task.about, name: originName(props.task.about, placesOf(workspace.state)) });
  const project = computed(() => (board.tells('project') ? projects.nameBeside(props.task.project) : ''));
  /** What a line on a phone says besides how the task stands: where its changes are, and its project. */
  const words = computed(() => { const { landed, pulls, size } = facts.value; return [landed?.text ?? '', ...pulls.map((p) => `#${p.number}`), size ? linesOf(size) : '', project.value]; });
  const spec = computed(() => (board.large ? props.task.spec_source_path?.split('/').at(-1)?.replace(/\.md$/, '') ?? '' : ''));

  const since = computed(() => {
    const { status, created_at, updated_at, started_at } = props.task;
    const column = COLUMN_OF[status];
    return { at: column === 'backlog' ? created_at : column === 'progress' ? started_at ?? updated_at : updated_at, what: SINCE[column] };
  });
  const dated = computed(() => `${since.value.what} ${dateTime(since.value.at)}`);
  /** For how long the task has waited for the person. */
  const waited = steady(() => (facts.value.waits ? roughly(now.value - instant(since.value.at)) : ''));

  const spent = computed(() => {
    const { cost_usd } = usedInAll(props.task).usage;
    return board.large && cost_usd ? cost(cost_usd) : '';
  });

  const main = computed(() => {
    const step = actions.onCard(props.task);
    return step && { id: step, ...actions.named(props.task, step) };
  });
  const offered = steady(() => actions.offered(props.task));
  // A task that is over needs no next step; running it again is in the menu.
  const menu = computed(() => actions.menu(props.task, offered.value.filter((a) => a !== main.value?.id)));

  const KEYS: [ShortcutId, TaskAction[]][] = [
    ['cardStart', ['start']], ['cardPlan', ['plan']], ['cardDone', ['done']], ['cardRetry', ['resume', 'retry']],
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

  return { board, actions, name, naming, facts, late, reporter, app, live, pullsBeside, model, words, excerpt, tags, origin, project, spec, dated, waited, spent, main, menu, onKeydown, fresh };
}
