// The settings the server keeps in its settings file, and saving some of them.
import { api } from '../api/client';
import type { EnvConfig, EnvUpdatePayload } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useResource } from '../ui/resource';

export function useEnv() {
  const config = useConfigStore();
  const env = useResource(async (signal) => {
    // What a page says beside the settings is in the configuration, and comes with them.
    const [settings] = await Promise.all([api<EnvConfig>('GET', '/api/env', undefined, signal), config.server ?? config.load()]);
    return settings;
  });

  /** Sends only what is given; the server leaves the rest as it is. */
  async function save(patch: EnvUpdatePayload) {
    await api('PUT', '/api/env', patch);
    // Other screens read some of the same values from the configuration.
    await Promise.all([env.reload(), config.load()]);
  }
  return { env, save };
}
