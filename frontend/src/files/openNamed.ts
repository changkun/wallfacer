// Opens a file that something names, such as an answer of an agent: an artifact on its own page,
// and any other file in Files.
import { useRouter } from 'vue-router';
import { artifactLink, fileLink } from '../lib/links';
import { inFolder } from '../lib/paths';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

export function useOpenNamed() {
  const router = useRouter();
  const workspace = useOpenWorkspaceStore();
  return ({ path, line }: { path: string; line?: number }) => router.push((inFolder(path, workspace.pagesFolder) ? artifactLink : fileLink)(path, line));
}
