// The files of the folder artifacts/ of the open workspace.
import { api } from '../api/client';
import type { ArtifactInfo, ArtifactList } from '../api/types';
import { inWorkspace } from '../stores/openWorkspace';

/** Whether it is a page, and no file that a page is made of. */
export const isPage = (a: ArtifactInfo) => /\.html?$/i.test(a.name);

/** The pages, and after them the files that pages are made of; the newest first in both, as the server sends them. */
export async function loadArtifacts(signal?: AbortSignal): Promise<ArtifactInfo[]> {
  const { artifacts } = await api<ArtifactList>('GET', inWorkspace('/artifacts'), undefined, signal);
  const files = artifacts ?? [];
  return [...files.filter(isPage), ...files.filter((a) => !isPage(a))];
}
