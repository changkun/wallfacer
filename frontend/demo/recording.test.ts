import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { leaksIn } from '../scripts/ui-shots/clean.mjs';
import { PERSON } from './computer';

const folder = join(import.meta.dirname, 'recording');
const files = readdirSync(folder, { recursive: true, encoding: 'utf8' }).filter((name) => /\.\w+$/.test(name));

describe('the recording', () => {
  it.each(files)('%s has nothing of the computer that made it', (name) => {
    // A picture is read as well: some programs write into it who has made it.
    expect(leaksIn(readFileSync(join(folder, name), 'latin1'))).toEqual([]);
  });

  it('would be refused with a home folder, a temporary one or a key in it', () => {
    for (const text of ['/Users/somebody/agentlog', '/private/var/x', '/var/folders/ab/T', 'sk-ant-0123456789', 'ghp_0123456789abcdefghijABCDEFGHIJ']) expect(leaksIn(`"${text}"`)).not.toEqual([]);
  });
});

it('has the address of its person in no file, where a program that collects addresses would find it', () => {
  const all = readdirSync(import.meta.dirname, { recursive: true, encoding: 'utf8' }).filter((name) => /\.\w+$/.test(name));
  expect(PERSON.email).toMatch(/^\w+@\w+\.\w+$/);
  expect(all.filter((name) => readFileSync(join(import.meta.dirname, name), 'latin1').includes(PERSON.email))).toEqual([]);
});
