// The settings the server keeps in its settings file, and saving some of them.
import { call, type BodyOf } from '../stores/call';
import { useConfigStore } from '../stores/config';
import { useResource } from '../ui/resource';

/** What is saved. A field that is left out stays as it is, and so does an empty secret. */
export type EnvChange = BodyOf<'PUT /api/env'>;

export function useEnv() {
  const config = useConfigStore();
  const env = useResource(async (signal) => {
    // What a page says beside the settings is in the configuration, and comes with them.
    const [settings] = await Promise.all([call('GET /api/env', { signal }), config.server ?? config.load()]);
    return settings;
  });

  /** Sends only what is given; the server leaves the rest as it is. */
  async function save(body: EnvChange) {
    await call('PUT /api/env', { body });
    // Other screens read some of the same values from the configuration.
    await Promise.all([env.reload(), config.load()]);
  }
  return { env, save };
}
