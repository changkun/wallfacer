import { expect, test } from 'vitest';
import { draw, HEIGHT, RESULT, TASK, type Drawing } from './fleetLayout';
import type { Coordination, Step } from './flowDraft';

const stages = (text: string): Step[][] => text.split(' ').map((stage) => stage.split(',').map((agent) => ({ agent, name: agent, optional: false, from: '' })));
const at = (drawing: Drawing, id: string) => drawing.boxes.find((b) => b.id === id)!;
const pairs = (drawing: Drawing, kind: string) => drawing.lines.filter((l) => l.kind === kind).map((l) => `${l.from}>${l.to}`);

test.each<[string, Coordination, number]>([
  ['a b c,d,e', 'sequence', 300], ['a b c,d,e', 'sequence', 700], ['a b c,d,e', 'sequence', 1000],
  ['a b c d e f g h i j', 'sequence', 1000], ['a,b,c,d,e,f,g', 'sequence', 330],
  ['a b c d e f g h', 'lead', 300], ['a b c d e f g h', 'mesh', 900],
])('%s as %s is drawn whole at %i', (text, how, width) => {
  const { boxes, height } = draw(stages(text), how, width);
  expect(boxes).toHaveLength(text.replace(/[ ,]/g, '').length + 2);
  for (const b of boxes) {
    expect(b.x).toBeGreaterThanOrEqual(0);
    expect(b.x + b.width).toBeLessThanOrEqual(width);
    expect(b.y + HEIGHT).toBeLessThanOrEqual(height);
    expect(b.width).toBeGreaterThanOrEqual(64);
    for (const other of boxes) {
      if (other !== b) expect(other.x >= b.x + b.width || b.x >= other.x + other.width || other.y >= b.y + HEIGHT || b.y >= other.y + HEIGHT).toBe(true);
    }
  }
});

test('a fixed order goes to the right where there is room and down where there is none', () => {
  const wide = draw(stages('a b,c'), 'sequence', 900);
  expect(at(wide, 'a').x).toBeLessThan(at(wide, 'b').x);
  expect(at(wide, 'b').x).toBe(at(wide, 'c').x);
  const narrow = draw(stages('a b,c'), 'sequence', 320);
  expect(at(narrow, 'a').y).toBeLessThan(at(narrow, 'b').y);
  expect(at(narrow, 'b').y).toBe(at(narrow, 'c').y);
  expect(pairs(wide, 'next')).toEqual([`${TASK}>a`, 'a>b', 'a>c', `b>${RESULT}`, `c>${RESULT}`]);
});

test('the first agent stands above those it hands work to', () => {
  const lead = draw(stages('a b c'), 'lead', 600);
  expect(at(lead, 'a').y).toBe(at(lead, TASK).y);
  expect(at(lead, 'b').y).toBeGreaterThan(at(lead, 'a').y);
  expect(pairs(lead, 'hands')).toEqual(['a>b', 'a>c']);
  expect(pairs(lead, 'any')).toEqual([]);
  expect(pairs(draw(stages('a b c'), 'mesh', 600), 'any')).toEqual(['b>c']);
});

test('a place that was chosen is kept where it fits', () => {
  const kept = { b: { x: 400, y: 200 }, gone: { x: 5000, y: 0 } };
  expect(at(draw(stages('a b c'), 'lead', 600, kept), 'b')).toMatchObject({ x: 400, y: 200 });
  // A line to a place further up leaves at the top.
  const above = draw(stages('a b c'), 'mesh', 600, { b: { x: 0, y: 300 }, c: { x: 300, y: 150 } });
  expect(above.lines.at(-1)!.path).toMatch(/^M\d+ 300C.* 200$/);
  expect(at(draw(stages('a b c'), 'lead', 320, kept), 'b').x).toBeLessThan(320);
  expect(at(draw(stages('a b c'), 'sequence', 900, kept), 'b').x).not.toBe(400);
});
