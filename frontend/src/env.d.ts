/// <reference types="vite/client" />

declare module '*.vue' {
  import type { DefineComponent } from 'vue';
  const component: DefineComponent<object, object, unknown>;
  export default component;
}

declare const __WALLFACER_VERSION__: string;

interface WallfacerBootConfig {
  serverApiKey?: string;
  /** The page comes from the server where people meet, and not from one that runs agents. */
  server?: boolean;
  version: string;
}

interface Window {
  __WALLFACER__?: WallfacerBootConfig;
  /** Where Excalidraw finds its fonts. */
  EXCALIDRAW_ASSET_PATH?: string;
}
