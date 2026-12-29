import { expect, test } from 'vitest';
import type { ReviewFork } from '../../api/types.gen';
import { faultsOf } from './faults';

const at = '2026-12-29T10:00:00Z';
const debate = (...bodies: string[]): ReviewFork => ({
  index: 1, rounds: bodies.map((body, i) => ({ round: i + 1, role: i % 2 ? 'proposer' : 'critic', body, ts: at })),
});
const FIRST = `# Critic 1 - round 1 attacks

aspect: correctness

## c1-1 [internal/report/csv.go:22]

claim: A name that begins with \`=\` runs
as a formula.

expected violation: A name must stay a text.

reproduction:
\`\`\`
## c9-9 [not/a/head.go:1]
tally export
\`\`\`

---

## c1-2 [internal/report/csv.go:20]

claim: The hours count for the first day.

expected violation: Each line has the hours of its day.

reproduction:
\`\`\`
tally export --week 1
\`\`\``;
const ANSWER = 'agree c1-1: It is written as it is.\nA quote would keep it a text.\n\nrebut c1-2: `tally week` counts it the same way.';
const LAST = `# Critic 1 - round 3 attacks

aspect: correctness

## c1-1 [internal/report/csv.go:22] (re-attack)

claim: It still runs as a formula.

expected violation: A name must stay a text.

reproduction:
\`\`\`
tally export | tail -1
\`\`\`

---

## c1-2 [internal/report/csv.go:20] (withdraw)

reason: The spec asks for it.`;
const brief = (...bodies: string[]) => faultsOf([debate(...bodies)]).faults.map((f) => [f.id, f.standing, ...f.talk.map((s) => `${s.by}: ${s.text}`)]);

test('each problem of a review has its place, a sentence, and what is needed to judge it', () => {
  const { faults, rest } = faultsOf([debate(FIRST)]);
  expect(faults).toMatchObject([
    { place: 'internal/report/csv.go:22', says: 'A name that begins with `=` runs\nas a formula.', expected: 'A name must stay a text.', how: '## c9-9 [not/a/head.go:1]\ntally export', standing: 'open' },
    { place: 'internal/report/csv.go:20', says: 'The hours count for the first day.', how: 'tally export --week 1', standing: 'open' },
  ]);
  expect(rest).toEqual([]);
});

test('what the two said about a problem stands with it, and decides how it stands', () => {
  expect(brief(FIRST, ANSWER)).toEqual([
    ['c1-1', 'confirmed', 'agent: It is written as it is.\nA quote would keep it a text.'], ['c1-2', 'disputed', 'agent: `tally week` counts it the same way.'],
  ]);
  expect(brief(FIRST, ANSWER, LAST)).toEqual([
    ['c1-1', 'confirmed', 'agent: It is written as it is.\nA quote would keep it a text.', 'reviewer: It still runs as a formula.\n\n```\ntally export | tail -1\n```'],
    ['c1-2', 'dismissed', 'agent: `tally week` counts it the same way.', 'reviewer: The spec asks for it.'],
  ]);
});

test('what the reviewer has given up stands after what still holds', () => {
  expect(brief(FIRST, 'rebut c1-1: No.', LAST.replace('c1-1', 'x').replace('c1-2', 'c1-1').replace('x', 'c1-2')).map(([id, standing]) => [id, standing]))
    .toEqual([['c1-2', 'open'], ['c1-1', 'dismissed']]);
});

test('a text of another form is kept as it is', () => {
  const { faults, rest } = faultsOf([debate('The change looks right.', 'agree c4-1: A problem that nobody has raised.')]);
  expect(faults).toEqual([]);
  expect(rest).toEqual([{ by: 'reviewer', round: 1, at, text: 'The change looks right.' }, { by: 'agent', round: 2, at, text: ': A problem that nobody has raised.'.slice(2) }]);
});
