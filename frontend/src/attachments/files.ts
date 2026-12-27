// The files that a person gives to an agent: how they come out of a drop or the
// clipboard, how the server keeps them, and where they are to be seen.
import { request, withAuthToken } from '../api/client';
import type { AttachedFile } from '../api/types';
import { bytes, plural } from '../lib/format';
import { inWorkspace } from '../stores/openWorkspace';
import type { ListedFile } from '../ui/FileList.vue';

/** What the server takes with one text; see internal/attachment. */
export const MOST_FILES = 20;
export const MOST_BYTES = 25 * 1024 * 1024;

/** A file as a list shows it, with its address at the server. */
export const listed = ({ id, name, size, type }: AttachedFile, address: string): ListedFile => (
  { id, name, size, href: withAuthToken(address), picture: type.startsWith('image/') });

/** One that is not sent yet. */
export const unsent = (file: AttachedFile) => listed(file, inWorkspace(`/attachments/${file.id}`));
/** One of a task or a chat, which is named by its address in the workspace. */
export const fileOf = (owner: string, file: AttachedFile) => listed(file, inWorkspace(`${owner}/files/${encodeURIComponent(file.name)}`));
export const filesOf = (owner: string, files: AttachedFile[] | undefined) => (files ?? []).map((file) => fileOf(owner, file));

export const idsOf = (files: AttachedFile[]) => files.map((f) => f.id);

/** Hands a file to the server, which keeps it until it is sent with a text. */
export async function keepFile(file: File, address = inWorkspace('/attachments')): Promise<AttachedFile> {
  const answer = await request('POST', `${address}?name=${encodeURIComponent(file.name)}`, { body: file });
  return await answer.json() as AttachedFile;
}

/**
 * Which of the files can go with a text that has some already, and why others
 * cannot. The browser would report one that is too large as a lost connection.
 */
export function fitting(files: File[], already: number): { fit: File[]; problem: string } {
  if (already + files.length > MOST_FILES) return { fit: [], problem: `At most ${MOST_FILES} files can go with one text, and ${plural(already + files.length, 'file')} would.` };
  const large = files.filter((f) => f.size > MOST_BYTES);
  return {
    fit: files.filter((f) => f.size <= MOST_BYTES),
    problem: large.map((f) => `“${f.name}” has ${bytes(f.size)}, and a file can have ${bytes(MOST_BYTES)} at most.`).join(' '),
  };
}

/** What was dropped. A browser hands over a folder as a file that cannot be read. */
export function dropped(data: DataTransfer | null): { files: File[]; folder: boolean } {
  const folders = [...data?.items ?? []].map((item) => item.webkitGetAsEntry?.()).filter((entry) => entry?.isDirectory).map((entry) => entry!.name);
  return { files: [...data?.files ?? []].filter((f) => !folders.includes(f.name)), folder: folders.length > 0 };
}

/**
 * The files in the clipboard, or none when it is the text beside them that a person
 * wants: a program for tables or texts adds a picture of what was copied. A system
 * that copies files adds their names.
 */
export function pasted(data: DataTransfer | null, now = new Date()): File[] {
  const files = [...data?.files ?? []];
  const lines = data?.getData('text/plain').split(/[\r\n]+/).filter((line) => line.trim()) ?? [];
  if (!lines.every((line) => files.some((f) => f.name === line))) return [];
  return files.map((f) => named(f, now));
}

/** Browsers call every picture of the clipboard "image.png", so it gets the time as its name. */
function named(file: File, now: Date): File {
  const ending = /^image(\.\w+)$/.exec(file.name)?.[1];
  if (!ending) return file;
  return new File([file], `picture-${now.toTimeString().slice(0, 8).replaceAll(':', '')}${ending}`, { type: file.type });
}
