import { describe, expect, it, vi } from 'vitest';
import { useT } from '.';
import { en } from './en';
import { zh } from './zh';

describe('i18n dictionaries', () => {
  it('speaks the language of the browser, and English for any other than Chinese', () => {
    for (const [language, words] of [['zh-CN', zh], ['en-US', en], ['sv', en]] as const) {
      vi.stubGlobal('navigator', { language });
      expect(useT()('auth.device.retry')).toBe(words['auth.device.retry']);
    }
    vi.unstubAllGlobals();
  });

  it('en and zh have identical key sets', () => {
    const enKeys = Object.keys(en).sort();
    const zhKeys = Object.keys(zh).sort();
    const missingInZh = enKeys.filter(k => !(k in zh));
    const missingInEn = zhKeys.filter(k => !(k in en));
    expect(missingInZh, 'keys present in en but missing in zh').toEqual([]);
    expect(missingInEn, 'keys present in zh but missing in en').toEqual([]);
  });

  // Words for things Wallfacer does not have (containers, a build step, modes of
  // the plan), names the console does not use, and dashes.
  it('names nothing that Wallfacer does not have, and has no dashes', () => {
    const banned = [/container/i, /podman/i, /docker/i, /sandbox image/i, /wallfacer exec\b/i, /容器/, /沙箱镜像/, /autoimplement/i, /spec mode/i, /规格模式/, /custom harness/i, /(six|六)[- ]?(state|状态)/i, /host process/i, /主机进程/, /&mdash;/i, /—/];
    for (const dict of [en, zh]) {
      for (const [key, value] of Object.entries(dict)) {
        for (const pattern of banned) {
          expect(pattern.test(value), `${key} = "${value}" matches banned ${pattern}`).toBe(false);
        }
      }
    }
  });
});
