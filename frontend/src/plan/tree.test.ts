import { describe, expect, it } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';
import { aSpec, aTree } from '../../tests/specs';
import { useSpecStore, type SpecFolder } from '../stores/specs';
import { below, between, nothingFor, rowsOf as makeRows, wayTo, type Making, type TreeFilter } from './tree';

const all: TreeFilter = { status: 'all', archived: false, text: '', shows: () => true };
const keyOf: Making['keyOf'] = ({ path }) => path;
const rowsOf = (folder: SpecFolder, filter: TreeFilter, turned: Set<string>, order: Making['order'] = 'plan') => makeRows(folder, { filter, order, turned, keyOf });
const everything = new Set(['__track__local', '__track__cloud', '__track__other', 'specs/local/big.md', 'specs/local/big/two.md']);

function folder() {
  setActivePinia(createPinia());
  const specs = useSpecStore();
  specs.applyTree(aTree({ '/a': [
    aSpec('specs/local/big.md', { title: 'Big', status: 'validated' }, { children: ['specs/local/big/one.md', 'specs/local/big/two.md'], is_leaf: false, dispatchable: true }),
    aSpec('specs/local/big/one.md', { title: 'One', status: 'testing' }, { depth: 1 }),
    aSpec('specs/local/big/two.md', { title: 'Two', status: 'validated' }, { depth: 1, children: ['specs/local/big/two/deep.md'], is_leaf: false, dispatchable: true }),
    aSpec('specs/local/big/two/deep.md', { title: 'Deep', status: 'archived' }, { depth: 2 }),
    aSpec('specs/cloud/done.md', { title: 'Done', status: 'complete' }),
    aSpec('specs/cloud/old.md', { title: 'Old', status: 'archived' }),
    aSpec('specs/notes.md', { title: 'Notes', status: '' as never, doc: true }),
  ] }));
  return specs.folders[0];
}
const labels = (rows: ReturnType<typeof rowsOf>) => rows.map((r) => `${'  '.repeat(r.level - 1)}${r.label}${r.group ? ` ${r.group.all.length}` : ''}`);

describe('the list of specs', () => {
  it('starts with closed tracks and how many specs each has', () => {
    expect(labels(rowsOf(folder(), all, new Set()))).toEqual(['local 3', 'cloud 1', 'Other 1']);
  });

  it('shows what is open, level by level, without what is archived', () => {
    expect(labels(rowsOf(folder(), all, everything))).toEqual(['local 3', '  Big', '    One', '    Two', 'cloud 1', '  Done', 'Other 1', '  Notes']);
  });

  it('opens the way to every match of a filter, and leaves out tracks without one', () => {
    expect(labels(rowsOf(folder(), { ...all, status: 'testing' }, new Set()))).toEqual(['local 1', '  Big', '    One']);
    expect(labels(rowsOf(folder(), { ...all, text: 'cloud/' }, new Set()))).toEqual(['cloud 1', '  Done']);
  });

  it('has the archived specs too when they are wanted, beside those of any status', () => {
    expect(labels(rowsOf(folder(), { ...all, archived: true }, new Set()))).toEqual(['local 4', 'cloud 2', 'Other 1']);
    expect(labels(rowsOf(folder(), { ...all, status: 'testing', archived: true }, new Set()))).toEqual(['local 2', '  Big', '    One', '    Two', '      Deep', 'cloud 1', '  Old']);
  });

  it('puts those that are below the same one into the order that was asked for', () => {
    const f = folder();
    f.nodes[2].spec.updated = '2026-12-24';
    expect(labels(rowsOf(f, all, everything, 'changed')).slice(0, 4)).toEqual(['local 3', '  Big', '    Two', '    One']);
  });

  it('counts neither documents nor finished specs as open', () => {
    expect(labels(rowsOf(folder(), { ...all, status: 'open' }, new Set()))).toEqual(['local 3', '  Big', '    One', '    Two']);
  });

  it('says what is missing', () => {
    expect(nothingFor({ ...all, status: 'testing' })).toBe('No specs that are testing here.');
    expect(nothingFor({ ...all, text: ' rail ' })).toBe('No specs match “rail”.');
  });
});

describe('a spec in the list', () => {
  it('is reached through its track and its parents', () => {
    const f = folder();
    expect(wayTo(f, f.nodes[3], ({ workspace, path }) => workspace + path)).toEqual(['/a__track__local', '/aspecs/local/big.md', '/aspecs/local/big/two.md']);
  });

  it('is selected with what lies between it and the last one, in either direction', () => {
    const rows = rowsOf(folder(), all, everything);
    const titles = (a: string, b: string) => between(rows, a, b).map((s) => s.spec.title);
    expect(titles('specs/local/big.md', 'specs/cloud/done.md')).toEqual(['Big', 'Two']);
    expect(titles('specs/local/big/two.md', 'specs/local/big.md')).toEqual(['Big', 'Two']);
    expect(titles('gone', 'specs/local/big.md')).toEqual([]);
  });

  it('has below it what is not archived', () => {
    const f = folder();
    expect(below(f.nodes, f.nodes[0]).map((s) => s.spec.title)).toEqual(['One', 'Two']);
  });
});
