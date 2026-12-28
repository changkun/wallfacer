import { expect, test } from 'vitest';
import { layersOf, layout } from './layout';

const nodes = (...ids: string[]) => ids.map((id) => ({ id }));
const edge = (from: string, to: string) => ({ from, to });

test('a node comes after everything it waits for, and what nothing depends on stands apart', () => {
  const { layers, alone } = layersOf(nodes('alone', 'c', 'b', 'a'), [edge('a', 'b'), edge('b', 'c'), edge('a', 'c')]);
  expect(layers).toEqual([['a'], ['b'], ['c']]);
  expect(alone).toEqual(['alone']);
});

test('nodes that wait for each other in a circle are still placed', () => {
  expect(layout(nodes('a', 'b', 'c'), [edge('a', 'b'), edge('b', 'a'), edge('c', 'c')], { width: 600, height: 400 }).size).toBe(3);
});

test('a node stands beside the one it comes from', () => {
  const { layers } = layersOf(nodes('a', 'b', 'c', 'z', 'y', 'x'), [edge('a', 'x'), edge('b', 'y'), edge('c', 'z')]);
  expect(layers[1]).toEqual(['x', 'y', 'z']);
});

test('many nodes fill the shape of the area, and none covers another', () => {
  const many = nodes(...Array.from({ length: 60 }, (_, i) => `n${i}`));
  const shape = (width: number, height: number) => {
    const at = [...layout(many, [], { width, height }).values()];
    expect(new Set(at.map((p) => `${p.x},${p.y}`)).size).toBe(60);
    return Math.max(...at.map((p) => p.x)) / (Math.max(...at.map((p) => p.y)) || 1);
  };
  expect(shape(1000, 500)).toBeGreaterThan(1.3);
  expect(shape(350, 500)).toBeLessThan(1);
});

test('in a high area, what stands alone goes under the others', () => {
  const alone = Array.from({ length: 12 }, (_, i) => `n${i}`);
  const at = layout(nodes('a', 'b', 'c', 'd', ...alone), [edge('a', 'b'), edge('b', 'c'), edge('c', 'd')], { width: 300, height: 500 });
  expect(Math.min(...alone.map((id) => at.get(id)!.y))).toBeGreaterThan(at.get('a')!.y);
  expect(new Set([...at.values()].map((p) => `${p.x},${p.y}`)).size).toBe(16);
});
