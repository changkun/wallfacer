import { expect, test } from 'vitest';
import { namesWithRoom, wrap } from './names';

test('a name is broken between words and cut off when it is too long', () => {
  expect(wrap('Hosted Board Deployment', 124)).toEqual(['Hosted Board', 'Deployment']);
  expect(wrap('Third-party OIDC providers for sign-in on every device', 72)).toEqual(['Third-party', 'OIDC…']);
  expect(wrap('Verification and Docs', 65)).toEqual(['Verification', 'and Docs']);
  expect(wrap('internal/agentgraph/adapter.go', 72)).toEqual(['internal/age', 'ntgraph/ada…']);
  expect(wrap('', 72)).toEqual([]);
});

test('where names would cover each other, the one that matters more is written', () => {
  const at = (id: string, x: number, y: number, always?: boolean) => ({ id, name: `A long name ${id}`, point: { x, y }, always });
  expect([...namesWithRoom([at('a', 0, 0), at('b', 30, 0), at('c', 300, 0)]).keys()]).toEqual(['a', 'c']);
  expect([...namesWithRoom([at('b', 30, 0, true), at('a', 0, 0)]).keys()]).toEqual(['b']);
  expect(namesWithRoom([at('a', 0, 0), at('b', 0, 40)]).get('a')).toEqual(['A long name a']);
  expect(namesWithRoom([at('a', 0, 0), at('b', 68, 0)]).get('b')).toEqual(['A long name', 'b']);
  // A name does not run over the mark of the node below.
  expect([...namesWithRoom([at('a', 0, 0), at('b', 0, 25)]).keys()]).toEqual(['b']);
});

test('names are measured where that is possible, and do not touch', () => {
  const wide = (text: string) => text.length * 10;
  expect(wrap('Hosted Board Deployment', 124, 2, wide)).toEqual(['Hosted Board', 'Deployment']);
  expect(wrap('Hosted Board Deployment', 100, 2, wide)).toEqual(['Hosted', 'Board…']);
  const at = [0, 90].map((x) => ({ id: `${x}`, name: 'MMMMMMMM', point: { x, y: 0 } }));
  expect(namesWithRoom(at, wide).size).toBe(2);
  expect(namesWithRoom(at, (text) => text.length * 11).size).toBe(1);
});

test('a name in Chinese breaks between its characters', () => {
  const wide = (text: string) => [...text].reduce((n, c) => n + (c > '\u2e80' ? 11 : 6), 0);
  expect(wrap('在页面上登录', 85, 2, wide)).toEqual(['在页面上登录']);
  expect(wrap('把一周的工时导出为 CSV', 85, 2, wide)).toEqual(['把一周的工时导', '出为 CSV']);
  expect(wrap('先看时区，再对比报告', 46, 2, wide)).toEqual(['先看时', '区，再…']);
});
