// Reads and saves one file of the workspace. The server gives the text as it
// is and a version of it, which a save names, so that it is refused when the
// file has another content by then.
import type { FileSaved } from '../api/types';
import { ApiError, request } from '../api/client';
import { t } from '../i18n';
import { bytes } from '../lib/format';
import { reason } from '../ui/action';
import { inWorkspace } from '../stores/openWorkspace';

export type FileContent =
  | { kind: 'text'; text: string; version: string }
  /** Something that is no text, such as a program, and what it shows if it is a picture. */
  | { kind: 'binary'; size: number; picture: Blob | null };

/** One file: by its full path, or a spec by the path that links have, wherever its file is. */
export type Which = { workspace: string } & ({ path: string } | { spec: string });

export async function readFile(which: Which, signal?: AbortSignal): Promise<FileContent> {
  const res = await request('GET', inWorkspace(`/explorer/file?${new URLSearchParams(which)}`), { signal });
  if (res.headers.get('X-File-Binary')) {
    const picture = res.headers.get('Content-Type')?.startsWith('image/') ? await res.blob() : null;
    return { kind: 'binary', size: Number(res.headers.get('X-File-Size')), picture };
  }
  const content = await res.arrayBuffer();
  try {
    // Strict, because a save would destroy what cannot be read. The mark that
    // some files begin with belongs to the text.
    const text = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(content);
    return { kind: 'text', text, version: res.headers.get('ETag') ?? '' };
  } catch {
    return { kind: 'binary', size: content.byteLength, picture: null };
  }
}

/** Returns the new version. An empty startedFrom saves over whatever is there. */
export async function saveFile(folder: string, path: string, text: string, startedFrom: string): Promise<string> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' };
  if (startedFrom) headers['If-Match'] = startedFrom;
  const res = await request('PUT', inWorkspace('/explorer/file'), { headers, body: JSON.stringify({ workspace: folder, path, content: text }) });
  await (res.json() as Promise<FileSaved>);
  return res.headers.get('ETag') ?? '';
}

/** Why a file could not be read or saved, with the sizes when it is too large. */
export function whyNot(e: unknown): string {
  if (e instanceof ApiError && e.code === 'file_too_large') {
    return t('It is {0}. The limit is {1}.', bytes(Number(e.details.size)), bytes(Number(e.details.max)));
  }
  return reason(e);
}

export const isGone = (e: unknown) => e instanceof ApiError && e.code === 'file_not_found';
export const hasChanged = (e: unknown) => e instanceof ApiError && e.code === 'file_changed';
