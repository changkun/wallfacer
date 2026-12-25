import { describe, it, expect, vi, beforeEach } from 'vitest';

// Mock the lazy-loaded mermaid module so we can drive parse()/render() outcomes.
vi.mock('mermaid', () => ({
  default: {
    initialize: vi.fn(),
    parse: vi.fn(),
    render: vi.fn(),
  },
}));

import mermaid from 'mermaid';
import { enhanceMermaid, reinitMermaidTheme } from './mermaidRender';

// makeBlock builds the placeholder the markdown fence renderer emits: a
// .mermaid-block with the source in a .mermaid-src <pre>, which is shown until
// (and if) rendering succeeds.
function makeBlock(code: string): HTMLElement {
  const wrap = document.createElement('div');
  const inner = document.createElement('div');
  inner.className = 'mermaid-block';
  const pre = document.createElement('pre');
  pre.className = 'mermaid-src';
  pre.appendChild(document.createElement('code')).textContent = code;
  inner.appendChild(pre);
  wrap.appendChild(inner);
  document.body.appendChild(wrap);
  return wrap;
}

describe('enhanceMermaid', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    document.body.innerHTML = '';
  });

  it('never calls render() (no bomb SVG) when the diagram is invalid', async () => {
    // parse() reports the diagram as invalid by returning false.
    (mermaid.parse as ReturnType<typeof vi.fn>).mockResolvedValue(false);

    const wrap = makeBlock('graph TD; A[/unterminated');
    await enhanceMermaid(wrap);

    // render() is the call that injects mermaid's "Syntax error" bomb into the
    // DOM and throws; guarding with parse() means it must not run at all.
    expect(mermaid.render).not.toHaveBeenCalled();

    const block = wrap.querySelector('.mermaid-block')!;
    expect(block.classList.contains('mermaid-rendered')).toBe(false);
    expect(block.classList.contains('mermaid-error')).toBe(true);
    // The source fallback stays visible instead of a bomb tile.
    expect(block.querySelector('.mermaid-src')).toBeTruthy();
    expect(block.querySelector('svg')).toBeNull();
  });

  it('renders valid diagrams into an SVG', async () => {
    (mermaid.parse as ReturnType<typeof vi.fn>).mockResolvedValue({});
    (mermaid.render as ReturnType<typeof vi.fn>).mockResolvedValue({
      svg: '<svg id="ok"></svg>',
    });

    const wrap = makeBlock('graph TD; A-->B');
    await enhanceMermaid(wrap);

    expect(mermaid.render).toHaveBeenCalledTimes(1);
    expect((mermaid.render as ReturnType<typeof vi.fn>).mock.calls[0][1]).toBe('graph TD; A-->B');
    const block = wrap.querySelector('.mermaid-block')!;
    expect(block.classList.contains('mermaid-rendered')).toBe(true);
    expect(block.classList.contains('mermaid-error')).toBe(false);
    expect(block.querySelector('svg')).toBeTruthy();
  });

  it('draws a diagram again in the colors of a new theme', async () => {
    (mermaid.parse as ReturnType<typeof vi.fn>).mockResolvedValue({});
    (mermaid.render as ReturnType<typeof vi.fn>).mockResolvedValue({ svg: '<svg></svg>' });
    const wrap = makeBlock('graph TD; A-->B');
    await enhanceMermaid(wrap);
    await reinitMermaidTheme();
    expect((mermaid.render as ReturnType<typeof vi.fn>).mock.calls.map((c) => c[1])).toEqual(['graph TD; A-->B', 'graph TD; A-->B']);
    expect(wrap.querySelectorAll('svg')).toHaveLength(1);
  });

  it('lets no diagram run scripts', async () => {
    (mermaid.parse as ReturnType<typeof vi.fn>).mockResolvedValue({});
    (mermaid.render as ReturnType<typeof vi.fn>).mockResolvedValue({ svg: '<svg></svg>' });
    await enhanceMermaid(makeBlock('graph TD; A-->B'));
    await reinitMermaidTheme();
    for (const [config] of (mermaid.initialize as ReturnType<typeof vi.fn>).mock.calls) expect(config.securityLevel).toBe('strict');
    expect(mermaid.initialize).toHaveBeenCalled();
  });
});
