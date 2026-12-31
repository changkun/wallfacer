// Opening a page of the console in the workspace that it is about: the addresses of the
// pages do not name it.
import { useRouter, type RouteLocationRaw } from 'vue-router';
import { useWorkspacesStore } from './workspaces';

export function useOpenPage() {
  const router = useRouter();
  const workspaces = useWorkspacesStore();
  return async (page: RouteLocationRaw, workspace?: string) => {
    if (workspace && !workspaces.isActive(workspace)) await workspaces.activate(workspace);
    await router.push(page);
  };
}
