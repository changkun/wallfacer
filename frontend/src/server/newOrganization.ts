import { useRouter } from 'vue-router';
import { t } from '../i18n';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { useProfileStore } from './profile';

/** Returns what asks for a name, makes the organization and opens it. */
export function useNewOrganization(): () => Promise<void> {
  const dialog = useDialogStore();
  const profile = useProfileStore();
  const router = useRouter();
  const making = useAction(async (name: string) => {
    const { slug } = await profile.ask('POST /api/o', { body: { name } });
    await profile.loaded.reload();
    await router.push(`/o/${slug}`);
  }, { failed: t('The organization was not created.') });
  return async () => {
    const name = await dialog.prompt({ title: t('New organization'), message: t('Name'), confirmLabel: t('Create') });
    if (name?.trim()) await making.run(name);
  };
}
