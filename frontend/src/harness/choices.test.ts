import { expect, it } from 'vitest';
import type { ServerConfig } from '../api/types';
import { harnessChoices, harnessChoicesWithDefault } from './choices';

const config = (over: Partial<ServerConfig>) => over as ServerConfig;

it('says why a harness cannot be used', () => {
  const choices = harnessChoices(config({
    sandboxes: ['claude', 'codex', 'pi'], sandbox_usable: { claude: true, codex: false, pi: false }, sandbox_reasons: { codex: 'No key.' },
  }));
  expect(choices).toEqual([
    { value: 'claude', label: 'Claude Code' },
    { value: 'codex', label: 'Codex', disabled: true, hint: 'No key.' },
    { value: 'pi', label: 'Pi', disabled: true, hint: 'Not set up on this computer' },
  ]);
});

it('names the default, and offers all before the configuration is there', () => {
  expect(harnessChoicesWithDefault(config({ default_sandbox: 'codex', sandboxes: ['codex'] }))[0]).toEqual({ value: '', label: 'Default (Codex)' });
  expect(harnessChoicesWithDefault(null)).toHaveLength(7);
});
