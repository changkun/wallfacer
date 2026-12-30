// The differences between two texts, line by line, in the form in which the
// changes of a task are shown.
import { definitionIn } from '../task/open/definition';
import type { DiffFile, DiffLine } from '../task/open/diff';

const AROUND = 3;
// Beyond this many pairs of lines the changed part is shown as a whole.
const MOST = 4_000_000;

/** What to do to the lines of a so that they become b, without their numbers. */
export function steps(a: string[], b: string[]): { kind: 'add' | 'del' | 'ctx'; text: string }[] {
  let start = 0;
  while (start < a.length && start < b.length && a[start] === b[start]) start++;
  let end = 0;
  while (end < a.length - start && end < b.length - start && a[a.length - 1 - end] === b[b.length - 1 - end]) end++;
  const x = a.slice(start, a.length - end);
  const y = b.slice(start, b.length - end);

  const same = (lines: string[]) => lines.map((text) => ({ kind: 'ctx' as const, text }));
  const middle: ReturnType<typeof steps> = [];
  let i = 0;
  let j = 0;
  if (x.length * y.length <= MOST) {
    // common[i][j]: how many lines x from i on and y from j on have in common.
    const width = y.length + 1;
    const common = new Uint32Array((x.length + 1) * width);
    for (let m = x.length - 1; m >= 0; m--) {
      for (let n = y.length - 1; n >= 0; n--) {
        common[m * width + n] = x[m] === y[n] ? common[(m + 1) * width + n + 1] + 1 : Math.max(common[(m + 1) * width + n], common[m * width + n + 1]);
      }
    }
    while (i < x.length && j < y.length) {
      if (x[i] === y[j]) { middle.push({ kind: 'ctx', text: x[i++] }); j++; }
      else if (common[(i + 1) * width + j] >= common[i * width + j + 1]) middle.push({ kind: 'del', text: x[i++] });
      else middle.push({ kind: 'add', text: y[j++] });
    }
  }
  while (i < x.length) middle.push({ kind: 'del', text: x[i++] });
  while (j < y.length) middle.push({ kind: 'add', text: y[j++] });
  return [...same(a.slice(0, start)), ...middle, ...same(a.slice(a.length - end))];
}

/** Compares two versions of a file. Lines far from any change are left out. */
export function compare(path: string, before: string, after: string): DiffFile {
  const lines: DiffLine[] = [];
  let oldLine = 0;
  let newLine = 0;
  for (const { kind, text } of steps(before.split('\n'), after.split('\n'))) {
    if (kind !== 'add') oldLine++;
    if (kind !== 'del') newLine++;
    lines.push({ kind, text, oldLine: kind === 'add' ? null : oldLine, newLine: kind === 'del' ? null : newLine });
  }
  const near = new Uint8Array(lines.length);
  lines.forEach((line, i) => { if (line.kind !== 'ctx') near.fill(1, Math.max(0, i - AROUND), i + AROUND + 1); });
  const shown: DiffLine[] = [];
  let within = '';
  lines.forEach((line, i) => {
    if (near[i] && i > 0 && !near[i - 1]) shown.push({ kind: 'cut', text: within, oldLine: null, newLine: null });
    if (near[i]) shown.push(line);
    if (line.kind !== 'del' && /^\S/.test(line.text)) within = definitionIn(line.text, path) || within;
  });
  const changed = lines.filter((l) => l.kind !== 'ctx');
  return {
    repository: '', path, from: '', change: 'changed', binary: false,
    adds: changed.filter((l) => l.kind === 'add').length, dels: changed.filter((l) => l.kind === 'del').length,
    lines: changed.length ? shown : [],
  };
}
