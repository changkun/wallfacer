import { describe, expect, it } from 'vitest';
import { place } from './place';

const view = { width: 1000, height: 800 };
const anchor = (left: number, top: number) => ({ left, top, right: left + 100, bottom: top + 30, width: 100 });

describe('place', () => {
  it('goes below the anchor, along its left edge', () => {
    expect(place(anchor(50, 100), { width: 200, height: 300 }, view)).toMatchObject({ left: '50px', top: '134px', maxHeight: '658px' });
  });
  it('a panel with a height of its own goes below when that much fits there', () => {
    const tall = { width: 200, height: 900 };
    expect(place(anchor(50, 400), tall, view, { maxHeight: 260 })).toMatchObject({ top: '434px', maxHeight: '260px' });
    expect(place(anchor(50, 700), tall, view, { maxHeight: 260 })).toMatchObject({ bottom: '104px', maxHeight: '260px' });
  });

  it('goes above when only there it fits', () => {
    const style = place(anchor(50, 700), { width: 200, height: 300 }, view);
    expect(style).toMatchObject({ bottom: '104px', maxHeight: '688px' });
    expect(style.top).toBeUndefined();
  });
  it('unfolds from the corner at the anchor', () => {
    expect(place(anchor(50, 100), { width: 200, height: 300 }, view).transformOrigin).toBe('left top');
    expect(place(anchor(500, 700), { width: 200, height: 300 }, view, { align: 'end' }).transformOrigin).toBe('right bottom');
  });
  it('stays on the screen', () => {
    expect(place(anchor(950, 100), { width: 200, height: 50 }, view).left).toBe('792px');
    expect(place(anchor(0, 100), { width: 200, height: 50 }, view, { align: 'end' }).left).toBe('8px');
  });
  it('lines up with the right edge, and is as wide as the anchor, when asked', () => {
    expect(place(anchor(400, 100), { width: 200, height: 50 }, view, { align: 'end', matchWidth: true })).toMatchObject({ left: '300px', minWidth: '100px' });
  });
});
