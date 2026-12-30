// What the members of an organization show of their work, live from their computers.
import { ref, shallowRef } from 'vue';
import type { TeamPerson, TeamWorkspace, TeamWorkspaceGone } from '../api/types';
import { t } from '../i18n';
import { useSse } from '../lib/useSse';
import type { Resource } from '../ui/resource';
import { useProfileStore } from './profile';

export interface Team {
  workspaces: TeamWorkspace[];
  people: TeamPerson[];
}

/** Follows the board of an organization for as long as the caller is there. */
export function useShownBoard(org: string): Resource<Team> {
  const profile = useProfileStore();
  const data = shallowRef<Team>();
  const error = ref('');
  const loading = ref(true);

  // The server begins with all that is there, and the people come behind it. After a
  // loss it begins again, and what is on the page stays until all of it has come.
  let coming: TeamWorkspace[] | undefined;
  const change = (to: (was: TeamWorkspace[]) => TeamWorkspace[]) => {
    if (coming) coming = to(coming);
    else if (data.value) data.value = { ...data.value, workspaces: to(data.value.workspaces) };
  };
  const without = (id: string) => (was: TeamWorkspace[]) => was.filter((w) => w.id !== id);

  const stream = useSse({
    url: `/api/o/${org}/board`,
    listeners: {
      workspace: (w) => change((was) => [...without((w as TeamWorkspace).id)(was), w as TeamWorkspace]),
      gone: (w) => change(without((w as TeamWorkspaceGone).id)),
      people: (people) => {
        data.value = { people: people as TeamPerson[], workspaces: coming ?? data.value?.workspaces ?? [] };
        coming = undefined;
        loading.value = false;
      },
    },
    onOpen: () => { coming = []; error.value = ''; },
    // Signed out, or no longer a member: the profile says which, and the page follows it.
    onRefused: (status) => {
      if (status === 401 || status === 404) void profile.loaded.reload();
      error.value = t('Retrying in a moment.');
      loading.value = false;
    },
  });
  return { data, error, loading, reload: async () => { loading.value = true; stream.retry(); } };
}
