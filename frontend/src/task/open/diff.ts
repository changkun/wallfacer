// Reads what a task changed, one patch over all its repositories, into files
// and lines. The server puts "=== name ===" before the patch of each repository.
import { t } from '../../i18n';
import { definitionIn } from './definition';

/** A cut is where lines of the file are left out. */
export type LineKind = 'add' | 'del' | 'ctx' | 'cut' | 'note';

export interface DiffLine {
  kind: LineKind;
  /** The code without the sign in front of it; of a cut, the name of the function after it, or ''. */
  text: string;
  /** Counted from 1; null on the side where the line does not exist. */
  oldLine: number | null;
  newLine: number | null;
}

export interface DiffFile {
  repository: string;
  path: string;
  /** The former path of a file that was moved. */
  from: string;
  change: 'added' | 'deleted' | 'moved' | 'changed';
  binary: boolean;
  adds: number;
  dels: number;
  lines: DiffLine[];
}

const REPOSITORY = /^=== (.+) ===$/;
const HUNK = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@ ?(.*)/;

/** Git writes a path with unusual characters in quotes, its bytes as octal numbers. */
function unquoted(path: string): string {
  if (!/^".*"$/.test(path)) return path;
  const plain: Record<string, number> = { n: 10, t: 9, r: 13, '"': 34, '\\': 92 };
  const bytes: number[] = [];
  const inner = path.slice(1, -1);
  for (let i = 0; i < inner.length; i++) {
    if (inner[i] !== '\\') { bytes.push(...new TextEncoder().encode(inner[i])); continue; }
    const octal = /^[0-7]{3}/.exec(inner.slice(i + 1));
    bytes.push(octal ? parseInt(octal[0], 8) : plain[inner[i + 1]] ?? inner.charCodeAt(i + 1));
    i += octal ? 3 : 1;
  }
  return new TextDecoder().decode(new Uint8Array(bytes));
}
const withoutSide = (path: string) => unquoted(path.replace(/\t$/, '')).replace(/^[ab]\//, '');

/** The path in "diff --git a/x b/x". Both halves are the same unless the file was moved, which later lines say. */
function pathOf(header: string): string {
  const both = header.slice('diff --git '.length);
  const quoted = /("(?:[^"\\]|\\.)*")$/.exec(both);
  return withoutSide(quoted ? quoted[1] : both.slice((both.length + 1) / 2));
}

export function parseDiff(patch: string): DiffFile[] {
  const files: DiffFile[] = [];
  let repository = '';
  let file: DiffFile | null = null;
  // What is left of the hunk, and where it stands. Inside a hunk a line is
  // told by its first character alone: code may look like a header.
  let [oldLeft, newLeft, oldLine, newLine] = [0, 0, 0, 0];

  for (const line of patch.split('\n')) {
    if (file && (oldLeft > 0 || newLeft > 0) && !line.startsWith('\\')) {
      const text = line.slice(1);
      if (line.startsWith('+')) {
        file.lines.push({ kind: 'add', text, oldLine: null, newLine: newLine++ });
        file.adds++; newLeft--;
      } else if (line.startsWith('-')) {
        file.lines.push({ kind: 'del', text, oldLine: oldLine++, newLine: null });
        file.dels++; oldLeft--;
      } else {
        file.lines.push({ kind: 'ctx', text, oldLine: oldLine++, newLine: newLine++ });
        oldLeft--; newLeft--;
      }
      continue;
    }
    const start = REPOSITORY.exec(line);
    if (start) {
      repository = start[1];
      file = null;
    } else if (line.startsWith('diff --git ')) {
      file = { repository, path: pathOf(line), from: '', change: 'changed', binary: false, adds: 0, dels: 0, lines: [] };
      files.push(file);
    } else if (file) {
      const hunk = HUNK.exec(line);
      if (hunk) {
        [oldLine, newLine] = [Number(hunk[1]), Number(hunk[3])];
        [oldLeft, newLeft] = [Number(hunk[2] ?? 1), Number(hunk[4] ?? 1)];
        file.lines.push({ kind: 'cut', text: definitionIn(hunk[5]!, file.path), oldLine: null, newLine: null });
      } else if (line.startsWith('\\')) file.lines.push({ kind: 'note', text: t('No newline at end of file'), oldLine: null, newLine: null });
      else if (line.startsWith('new file')) file.change = 'added';
      else if (line.startsWith('deleted file')) file.change = 'deleted';
      else if (line.startsWith('rename from ')) { file.change = 'moved'; file.from = unquoted(line.slice(12)); }
      else if (line.startsWith('rename to ')) file.path = unquoted(line.slice(10));
      else if (line.startsWith('+++ ') && line !== '+++ /dev/null') file.path = withoutSide(line.slice(4));
      else if (/^(Binary files |GIT binary patch)/.test(line)) file.binary = true;
    }
  }
  return files;
}

/** What somebody writes on a line of the changes. */
export interface LineComment {
  /** Where it belongs: the repository, the file, the side, the line and its code. After the file has changed, another line can have the number. */
  at: string;
  repository: string;
  path: string;
  /** The line in the new file, or in the old one for a line that was removed. */
  line: number;
  removed: boolean;
  code: string;
  text: string;
}

export function placeOf(file: Pick<DiffFile, 'repository' | 'path'>, line: DiffLine): string {
  return [file.repository, file.path, line.kind === 'del' ? 'old' : 'new', line.newLine ?? line.oldLine, line.text].join('\n');
}

export function commentOn(file: Pick<DiffFile, 'repository' | 'path'>, line: DiffLine, text: string): LineComment {
  return {
    at: placeOf(file, line), repository: file.repository, path: file.path, line: line.newLine ?? line.oldLine ?? 0, removed: line.kind === 'del', code: line.text, text,
  };
}

/** Where the last line of a comment that the server has is shown, or '' when it is not. */
export function placeIn(files: readonly DiffFile[], { folder, path, removed, to }: { folder: string; path: string; removed?: boolean; to: number }): string {
  const file = files.find((f) => f.repository === folder && f.path === path);
  const line = to ? file?.lines.find((l) => (removed ? l.oldLine : l.newLine) === to) : undefined;
  return file && line ? placeOf(file, line) : '';
}

/**
 * Where a comment is shown that was written on GitHub, or '' when its line is not there. The work
 * can have gone on since it was pushed: a line with its number is the right one only when it says
 * the same, and else the only one that does. Changes in one repository do not name it.
 */
export function placeOfCode(files: readonly DiffFile[], { repository, path, removed, line, code }: { repository: string; path: string; removed: boolean; line: number; code: string }): string {
  const file = files.find((f) => (!f.repository || f.repository === repository) && f.path === path);
  if (!file || !line) return '';
  const number = (l: DiffLine) => (removed ? l.oldLine : l.newLine);
  const same = file.lines.filter((l) => number(l) && l.text.trimEnd() === code.trimEnd());
  const at = same.find((l) => number(l) === line) ?? (same.length === 1 ? same[0] : undefined);
  return at ? placeOf(file, at) : '';
}

/** Tells a file from every other one of the task. */
export const fileKey = (file: Pick<DiffFile, 'repository' | 'path'>) => `${file.repository}\n${file.path}`;
