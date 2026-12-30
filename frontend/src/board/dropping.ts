// What a card can be dropped into, and what that does. A column of another status starts a
// task or takes one of the team; a column of a project, a tag or a person gives the task that.
// What a person cannot give by hand, such as the state of being done, takes no card.
import { ref } from 'vue';
import { t } from '../i18n';
import { useProjectsStore } from '../projects/projects';
import { useRoutineActions } from '../routines/schedule';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { useTaskActions } from '../task/actions';
import { stepsOf, useTeamSteps } from '../team/steps';
import { useTeamStore } from '../team/team';
import { useAction } from '../ui/action';
import type { Head } from '../ui/groups';
import { labelTag } from './tagBadge';
import { columnOf, type Placed } from './placed';
import type { GroupBy } from './view';

export function useDropping() {
  const team = useTeamStore();
  const tasks = useTaskStore();
  const projects = useProjectsStore();
  const actions = useTaskActions();
  const routine = useRoutineActions();
  const steps = useTeamSteps(() => team.board!);

  const giving = useAction((_card: Placed, give: () => Promise<unknown>) => give(), { failed: t('The task was not changed.'), key: (card) => card.id });

  /** The card that is dragged now. */
  const dragged = ref<Placed>();

  const taken = ({ team: work }: Placed) => !!work && stepsOf(team.board!.view, work).includes('take');

  /** What a drop does, or undefined where it cannot be dropped. */
  function into(by: GroupBy, { id }: Head, card: Placed): (() => unknown) | undefined {
    const { task, team: work } = card;
    if (by === 'status') {
      if (id !== 'progress' || columnOf(card) !== 'backlog') return undefined;
      if (work) return taken(card) ? () => steps.run(work, 'take') : undefined;
      return task.kind === 'routine' ? () => routine.runNow(task) : () => actions.run(task, 'start');
    }
    if (by === 'person') return work && id === team.board?.view.you && taken(card) ? () => steps.run(work, 'take') : undefined;
    if (!task) return undefined;
    if (by === 'project') return id === (task.project ?? '') ? undefined : () => giving.run(card, () => projects.take(id, { tasks: [task.id] }));
    if (by !== 'tag') return undefined;
    const had = labelTag(card.tags);
    const tags = had ? card.tags.flatMap((t) => (t === had ? (id && !card.tags.includes(id) ? [id] : []) : [t])) : [...card.tags, id];
    return id === had ? undefined : () => giving.run(card, () => tasks.send(task.id, call('PATCH /tasks/{id}', { id: task.id, body: { tags } })));
  }

  return { dragged, into };
}
