// What the repositories of the open workspace suggest for the way to a release, where that is
// not what is chosen. It changes nothing until the person takes it, and one that they put
// aside in this browser is not shown there again.
import { defineStore } from 'pinia';
import { computed, ref, watch } from 'vue';
import { t } from '../i18n';
import { getStored, setStored } from '../lib/storage';
import { call, type AnswerOf } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import { useResource } from '../ui/resource';
import { changeOf, offersOf, type Offer } from './choices';

export const useOffersStore = defineStore('shippingOffers', () => {
  const open = useOpenWorkspaceStore();
  const workspaces = useWorkspacesStore();
  const chosen = computed(() => JSON.stringify([open.state?.workspace.shipping, open.state?.workspace.shipping_of, open.state?.workspace.hooks]));

  // A failure is not shown: a suggestion is a help, and nothing is missing without it.
  const proposals = useResource(async (signal): Promise<AnswerOf<'GET /shipping/proposals'>> => {
    if (!open.folders.length) return { proposals: [] };
    return call('GET /shipping/proposals', { signal });
  }, { reloadOn: [chosen, () => open.foldersKey], forgetOn: [() => open.id] });

  const key = computed(() => `wallfacer-shipping-aside:${open.id}`);
  const aside = ref<string[]>([]);
  watch(key, () => { aside.value = JSON.parse(getStored(key.value) ?? '[]') as string[]; }, { immediate: true });
  const idOf = ({ names, shipping, check = '' }: Offer) => JSON.stringify([names, shipping.land, check, shipping.release, shipping.command]);
  const offers = computed(() => {
    const workspace = open.state?.workspace;
    return workspace ? offersOf(proposals.data.value?.proposals ?? [], workspace).filter((o) => !aside.value.includes(idOf(o))) : [];
  });
  function putAside(offer: Offer) {
    aside.value = [...aside.value, idOf(offer)];
    setStored(key.value, JSON.stringify(aside.value));
  }
  const taking = useAction((offer: Offer) => workspaces.update(open.id, changeOf(offer.patch, open.state!.workspace)), { failed: t('The change was not saved.') });

  return {
    offers, putAside,
    take: (offer: Offer) => taking.run(offer),
    busy: () => taking.busy(),
    reload: proposals.reload,
    /** Nobody has chosen anything for this workspace. */
    undecided: computed(() => proposals.data.value?.undecided ?? false),
    /** Whether there is something to offer is known. */
    known: computed(() => proposals.data.value !== undefined || !!proposals.error.value),
  };
});
