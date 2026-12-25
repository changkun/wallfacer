import { expect, test } from 'vitest';
import { namesWithRoom, wrap } from './names';

test('a name is broken between words and cut off when it is too long', () => {
  expect(wrap('Hosted Board Deployment', 21)).toEqual(['Hosted Board', 'Deployment']);
  expect(wrap('Third-party OIDC providers for sign-in on every device', 12)).toEqual(['Third-party', 'OIDC…']);
  expect(wrap('Verification and Docs', 11)).toEqual(['Verification', 'and Docs']);
  expect(wrap('internal/agentgraph/adapter.go', 12)).toEqual(['internal/age', 'ntgraph/ada…']);
  expect(wrap('', 12)).toEqual([]);
});

test('where names would cover each other, the one that matters more is written', () => {
  const at = (id: string, x: number, y: number, always?: boolean) => ({ id, name: `A long name ${id}`, point: { x, y }, always });
  expect([...namesWithRoom([at('a', 0, 0), at('b', 30, 0), at('c', 300, 0)]).keys()]).toEqual(['a', 'c']);
  expect([...namesWithRoom([at('b', 30, 0, true), at('a', 0, 0)]).keys()]).toEqual(['b']);
  expect(namesWithRoom([at('a', 0, 0), at('b', 0, 36)]).get('a')).toEqual(['A long name a']);
  expect(namesWithRoom([at('a', 0, 0), at('b', 68, 0)]).get('b')).toEqual(['A long name', 'b']);
  // A name does not run over the mark of the node below.
  expect([...namesWithRoom([at('a', 0, 0), at('b', 0, 25)]).keys()]).toEqual(['b']);
});
