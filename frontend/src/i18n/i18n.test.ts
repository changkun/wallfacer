import { describe, expect, it } from 'vitest';
import { en } from './en';
import { zh } from './zh';

describe('i18n dictionaries', () => {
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
