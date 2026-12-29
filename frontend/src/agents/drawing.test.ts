import { expect, test } from 'vitest';
import { draw, FIRST, HEIGHT, PERSON, TASK, type Drawing } from './drawing';
import type { Coordination, Step } from './workflow';

/** "a b,c>a" for a first, and then b beside c, which sends work back to a. */
const stages = (text: string): Step[][] => text.split(' ').filter(Boolean).map((stage) => stage.split(',').map((one) => {
  const [agent, backTo = ''] = one.split('>');
  return { agent, name: agent, optional: false, from: '', taskOnly: false, backTo, atMost: 3 };
}));
const at = (drawing: Drawing, id: string) => drawing.boxes.find((b) => b.id === id)!;
const pairs = (drawing: Drawing, kind: string) => drawing.lines.filter((l) => l.kind === kind).map((l) => `${l.from}>${l.to}`);

test.each<[string, Coordination, number]>([
  ['a b c,d,e', 'sequence', 300], ['a b c,d,e', 'sequence', 700], ['a b c,d,e', 'sequence', 1000],
  ['a b c d e f g h i j', 'sequence', 1000], ['a,b,c,d,e,f,g', 'sequence', 330], ['', 'sequence', 320], ['', 'mesh', 320],
  ['a b>a c>a d>b', 'sequence', 330], ['a b>a c>a', 'sequence', 900],
  ['a b c d e f g h', 'lead', 300], ['a b c d e f g h', 'mesh', 900],
])('%s as %s is drawn whole at %i', (text, how, width) => {
  const { boxes, gaps, backs, height } = draw(stages(text), how, width);
  // Without an agent, the first one has its place already.
  expect(boxes).toHaveLength((stages(text).flat().length || 1) + 2);
  for (const b of boxes) {
    expect(b.x).toBeGreaterThanOrEqual(0);
    expect(b.x + b.width).toBeLessThanOrEqual(width);
    expect(b.y + HEIGHT).toBeLessThanOrEqual(height);
    expect(b.width).toBeGreaterThanOrEqual(60);
    for (const other of boxes) {
      if (other !== b) expect(other.x >= b.x + b.width || b.x >= other.x + other.width || other.y >= b.y + HEIGHT || b.y >= other.y + HEIGHT).toBe(true);
    }
  }
  for (const { x, room } of backs) expect(x + room / 2).toBeLessThanOrEqual(width);
  for (const p of [...gaps, ...backs]) {
    expect(p.x).toBeGreaterThan(0);
    expect(p.x).toBeLessThan(width);
    expect(p.y).toBeLessThan(height);
    expect(boxes.some((b) => p.x > b.x && p.x < b.x + b.width && p.y > b.y && p.y < b.y + HEIGHT)).toBe(false);
  }
});

test('a fixed order goes to the right where there is room and down where there is none', () => {
  const wide = draw(stages('a b,c'), 'sequence', 900);
  expect(at(wide, 'a').x).toBeLessThan(at(wide, 'b').x);
  expect(at(wide, 'b').x).toBe(at(wide, 'c').x);
  const narrow = draw(stages('a b,c'), 'sequence', 320);
  expect(at(narrow, 'a').y).toBeLessThan(at(narrow, 'b').y);
  expect(at(narrow, 'b').y).toBe(at(narrow, 'c').y);
  expect(pairs(wide, 'next')).toEqual([`${TASK}>a`, 'a>b', 'a>c', `b>${PERSON}`, `c>${PERSON}`]);
  expect(wide.gaps.map((g) => g.at)).toEqual([0, 1, 2]);
  expect(narrow.gaps.map((g) => g.at)).toEqual([0, 1, 2]);
});

test('the place of the first agent is where that agent will be', () => {
  const [empty, one] = [draw([], 'sequence', 900), draw(stages('a'), 'sequence', 900)];
  expect({ ...at(empty, FIRST), id: 'a' }).toEqual(at(one, 'a'));
  expect([empty.height, empty.gaps]).toEqual([one.height, []]);
});

test('an agent that judges has a way back, below the drawing or at its side', () => {
  const wide = draw(stages('a b>a c>a'), 'sequence', 900);
  expect(wide.backs.map((b) => `${b.from}>${b.to}`)).toEqual(['b>a', 'c>a']);
  expect(wide.backs[0].y).toBeGreaterThan(HEIGHT);
  expect(wide.backs[1].y).toBeGreaterThan(wide.backs[0].y);
  const narrow = draw(stages('a b>a'), 'sequence', 320);
  expect(narrow.backs[0].x).toBeGreaterThan(at(narrow, 'a').x + at(narrow, 'a').width);
  expect(draw(stages('a b>gone'), 'sequence', 900).backs).toEqual([]);
  // One that works beside others stands under them, where nothing is in the way.
  const beside = draw(stages('a,b c>a,d'), 'sequence', 900);
  expect(at(beside, 'a').y).toBeGreaterThan(at(beside, 'b').y);
  expect(at(beside, 'c').y).toBeGreaterThan(at(beside, 'd').y);
});

test('the first agent stands above those it hands work to', () => {
  const lead = draw(stages('a b c>a'), 'lead', 600);
  expect(at(lead, 'a').y).toBe(at(lead, TASK).y);
  expect(at(lead, 'b').y).toBeGreaterThan(at(lead, 'a').y);
  expect(pairs(lead, 'hands')).toEqual(['a>b', 'a>c']);
  expect(pairs(lead, 'any')).toEqual([]);
  expect(lead.backs).toEqual([]);
  expect(lead.gaps.map((g) => g.at)).toEqual([3]);
  expect(pairs(draw(stages('a b c'), 'mesh', 600), 'any')).toEqual(['b>c']);
});
