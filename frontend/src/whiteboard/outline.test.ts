import { expect, it } from 'vitest';
import { outline, type Drawn } from './outline';

const at = (id: string, type: string, x: number, y: number, width: number, height: number, more: Partial<Drawn> = {}): Drawn => ({ id, type, x, y, width, height, ...more });
const text = (id: string, x: number, y: number, words: string, more: Partial<Drawn> = {}) => at(id, 'text', x, y, 80, 20, { text: words, ...more });
const arrow = (id: string, x: number, y: number, dx: number, dy: number, more: Partial<Drawn> = {}) =>
  at(id, 'arrow', x, y, Math.abs(dx), Math.abs(dy), { points: [[0, 0], [dx, dy]], endArrowhead: 'arrow', ...more });

it('names what is written in a shape, whichever way it got there', () => {
  expect(outline('Parts', [
    at('area', 'rectangle', -50, -50, 1000, 1000),
    at('page', 'rectangle', 0, 0, 200, 100), text('b', 20, 60, 'the hours\nof a week'), text('a', 20, 20, 'Page'),
    at('store', 'ellipse', 300, 0, 200, 100), text('c', 0, 900, 'Store', { containerId: 'store' }),
    at('symbol', 'line', 600, 0, 100, 100, { groupIds: ['g'] }), text('d', 600, 104, 'Database', { groupIds: ['g'] }),
    text('e', 2000, 2000, 'Move later'), text('f', 0, 3000, '  '),
  ])).toBe('# Parts\n\n## What is written in it\n\n- Page: the hours of a week\n- Database\n- Store\n- Move later\n');
});

it('says what an arrow connects, by what it is tied to or where it ends', () => {
  const said = outline('Parts', [
    at('page', 'rectangle', 0, 0, 200, 100), text('a', 20, 20, 'Page'),
    at('store', 'rectangle', 400, 0, 200, 100), text('b', 420, 20, 'Store'),
    at('blank', 'ellipse', 0, 400, 100, 100),
    arrow('tied', 900, 900, 10, 10, { startBinding: { elementId: 'page' }, endBinding: { elementId: 'store' } }),
    text('word', 900, 900, 'reads', { containerId: 'tied' }),
    arrow('loose', 390, 50, -180, 0),
    arrow('both', 50, 390, 0, -280, { startArrowhead: 'arrow' }),
    arrow('back', 210, 80, 180, 0, { startArrowhead: 'arrow', endArrowhead: null }),
    arrow('nowhere', 5000, 5000, 100, 100, { startBinding: { elementId: 'deleted' } }),
  ]);
  expect(said).toContain('- Page\n- Store\n');
  expect(said.split('## Arrows\n\n')[1].split('\n')).toEqual([
    '- Page → Store: reads', '- Store → Page', '- a shape without a name ↔ Page', '- Page ← Store', '- nothing → nothing', '',
  ]);
});

it('has the names of the frames, and no title without something below it', () => {
  expect(outline('Empty', [])).toBe('# Empty\n');
  expect(outline('Framed', [at('f', 'frame', 0, 0, 10, 10, { name: 'First screen' }), at('g', 'frame', 0, 0, 10, 10, { name: null })])).toBe('# Framed\n\n## Frames\n\n- First screen\n');
});
