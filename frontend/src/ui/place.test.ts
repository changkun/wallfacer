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
  it('goes to the side when asked: right, or left when only there it fits, as high as the anchor', () => {
    const at = (left: number, top: number) => place(anchor(left, top), { width: 300, height: 400 }, view, { beside: true });
    expect(at(50, 100)).toMatchObject({ left: '154px', top: '100px', transformOrigin: 'left 0px' });
    expect(at(700, 100)).toMatchObject({ left: '396px', top: '100px', transformOrigin: 'right 0px' });
  });
  it('moves up at the side as far as it has to, and is no higher than the screen', () => {
    const at = (height: number) => place(anchor(50, 700), { width: 300, height }, view, { beside: true });
    expect(at(400)).toMatchObject({ top: '392px', transformOrigin: 'left 308px' });
    expect(at(2000)).toMatchObject({ top: '8px', maxHeight: '784px' });
  });
  it('opens at the side where there is room for what comes later', () => {
    const at = (top: number, height: number) => place(anchor(50, top), { width: 300, height }, view, { beside: true, room: 120 }).top;
    expect(at(100, 400)).toBe('100px');
    expect(at(700, 400)).toBe('272px');
    expect(at(700, 700)).toBe('8px');
  });
  it('goes below or above when neither side has room', () => {
    const phone = { width: 390, height: 800 };
    expect(place(anchor(150, 100), { width: 320, height: 300 }, phone, { beside: true })).toMatchObject({ left: '62px', top: '134px' });
    expect(place(anchor(150, 700), { width: 320, height: 300 }, phone, { beside: true })).toMatchObject({ left: '62px', bottom: '104px' });
  });
  it('lines up with the right edge, and is as wide as the anchor, when asked', () => {
    expect(place(anchor(400, 100), { width: 200, height: 50 }, view, { align: 'end', matchWidth: true })).toMatchObject({ left: '300px', minWidth: '100px' });
  });
});
