import postcss from 'postcss';
import { describe, expect, it } from 'vitest';
import { hoverForPointers } from './hover';

const styled = (css: string) => postcss([hoverForPointers]).process(css, { from: undefined }).then((r) => r.css.replace(/\s*([{}])\s*/g, '$1'));

describe('the look under a pointer', () => {
  it('is left out where there is only a finger', async () => {
    expect(await styled('.btn:hover { color: red }')).toBe('@media (hover: hover){.btn:hover{color: red}}');
    expect(await styled('.btn:hover, .btn.on { color: red }')).toBe('.btn.on{color: red}@media (hover: hover){.btn:hover{color: red}}');
  });

  it('is not wrapped twice', async () => {
    expect(await styled('@media (hover: none) { li:hover { color: red } }')).toBe('@media (hover: none){li:hover{color: red}}');
  });

  it('may not hide another state in one list', async () => {
    await expect(styled('.a:is(:hover, .on) { color: red }')).rejects.toThrow('a selector of its own');
    await expect(styled('.a:is(.on, :hover) { color: red }')).rejects.toThrow('a selector of its own');
  });
});
