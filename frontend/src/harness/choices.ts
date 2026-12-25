// The harnesses that can be chosen for a task or a chat, and why one cannot.
import type { ServerConfig } from '../api/types';
import { HARNESS, labelOf } from '../lib/labels';

export interface HarnessChoice {
  value: string;
  label: string;
  hint?: string;
  disabled?: boolean;
}

export function harnessChoices(config: ServerConfig | null): HarnessChoice[] {
  // Before the configuration is there, every one that exists.
  const all = config?.sandboxes?.length ? config.sandboxes : Object.keys(HARNESS);
  return all.map((value) => {
    const label = labelOf(HARNESS, value, value);
    if (config?.sandbox_usable?.[value] !== false) return { value, label };
    return { value, label, disabled: true, hint: config.sandbox_reasons?.[value] || 'Not set up on this computer' };
  });
}

/** With the choice to leave it to the settings, which name one. */
export function harnessChoicesWithDefault(config: ServerConfig | null): HarnessChoice[] {
  const own = labelOf(HARNESS, config?.default_sandbox, '');
  return [{ value: '', label: own ? `Default (${own})` : 'Default' }, ...harnessChoices(config)];
}
