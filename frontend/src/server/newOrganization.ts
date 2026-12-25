import { useRouter } from 'vue-router';
import type { OrganizationPlace } from '../api/types';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { useProfileStore } from './profile';

/** Returns what asks for a name, makes the organization and opens it. */
export function useNewOrganization(): () => Promise<void> {
  const dialog = useDialogStore();
  const profile = useProfileStore();
  const router = useRouter();
  const making = useAction(async (name: string) => {
    const { slug } = await profile.ask<OrganizationPlace>('POST', '/api/o', { name });
    await profile.loaded.reload();
    await router.push(`/o/${slug}`);
  }, { failed: 'The organization was not created.' });
  return async () => {
    const name = await dialog.prompt({ title: 'New organization', message: 'Name', confirmLabel: 'Create' });
    if (name?.trim()) await making.run(name);
  };
}
