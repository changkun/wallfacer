// What a person does with a project besides opening it: the commands of its row and of its page.
import { computed } from 'vue';
import type { Project } from '../api/types';
import { t } from '../i18n';
import { mayChangeProject } from '../team/rights';
import { useTeamStore } from '../team/team';
import { useAction } from '../ui/action';
import type { MenuItem } from '../ui/AppMenu.vue';
import { FIRST, useProjectsStore } from './projects';

export function useProjectMenu(project: () => Project) {
  const projects = useProjectsStore();
  const team = useTeamStore();
  const mayChange = computed(() => !team.board || mayChangeProject(team.board.view, project().id));

  const turning = useAction(({ id }: Project, closed: boolean) => projects.change(id, { closed }), {
    failed: (_, closed) => (closed ? t('The project was not closed.') : t('The project was not reopened.')),
    done: (_, { name }, closed) => (closed ? t('“{0}” was closed.', name) : t('“{0}” was reopened.', name)),
    undo: (_, { id }, closed) => projects.change(id, { closed: !closed }),
  });
  const items = computed<MenuItem[]>(() => {
    const { id, closed } = project();
    if (!mayChange.value) return [{ id: 'edit', label: t('Details…'), icon: 'docs' }];
    return [
      { id: 'edit', label: t('Edit…'), icon: 'edit' },
      ...(closed ? [{ id: 'open', label: t('Reopen'), icon: 'restore' as const, disabled: turning.busy() }] : []),
      ...(!closed && id !== FIRST ? [{ id: 'close', label: t('Close'), icon: 'archive' as const, disabled: turning.busy() }] : []),
    ];
  });
  function choose(item: string) {
    if (item === 'edit') projects.editing = { id: project().id };
    else void turning.run(project(), item === 'close');
  }
  return { items, choose };
}
