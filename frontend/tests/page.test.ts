// Each test begins as if it were the first one of its file.
import { defineStore } from 'pinia';
import { expect, it } from 'vitest';
import { onScopeDispose } from 'vue';
import { stores } from './page';

let ticks = 0;
const useTicking = defineStore('ticking', () => {
  const timer = setInterval(() => { ticks++; }, 1);
  onScopeDispose(() => clearInterval(timer));
  return {};
});
const wait = (ms: number) => new Promise((r) => { setTimeout(r, ms); });

it('a store goes on while its test runs', async () => {
  stores();
  useTicking();
  await wait(20);
  expect(ticks).toBeGreaterThan(0);
});

it('and is gone in the next', async () => {
  const before = ticks;
  await wait(20);
  expect(ticks).toBe(before);
});
