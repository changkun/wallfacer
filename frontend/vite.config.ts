import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';
import { cp, writeFile } from 'node:fs/promises';

// The page without anything rendered into it, as the last step of the build
// writes it. The server hands it out for every address that was not rendered in
// advance: the console, whole, and the website's own pages behind a sign-in.
let emptyPage = '';

// Libraries do things that the policy of the pages forbids, and the browser
// reports each try. Some run text as a script to find the global object, and
// Excalidraw names esm.sh as a second place for each of its fonts. It also cuts
// the fonts of an exported drawing with a program that writes its own code. That
// is allowed in a worker, whose file has no policy, but the worker has to be
// built as one to start.
const withinPolicy = {
  name: 'within-policy',
  transform: (code: string) => (/return this|esm\.sh/.test(code) ? {
    code: code.replace(/(?:new )?Function\((["'])return this\1\)\(\)/g, 'globalThis')
      .replace('`https://esm.sh/', '`${location.origin}/')
      .replace('import("./subset-worker.chunk.js")', 'import("./subset-worker.chunk.js?worker&url").then((m) => ({ WorkerUrl: new URL(m.default, location.href) }))'),
    map: null,
  } : null),
};

const wfProxy = process.env.WF_PROXY || 'http://localhost:8080';

export default defineConfig({
  plugins: [vue(), withinPolicy],
  // latere-ui ships source SFCs; compile them for the SSG build and keep one Vue copy.
  resolve: { dedupe: ['vue'] },
  // Pre-bundle the Vue ecosystem together so esbuild's lazy __esm init keeps
  // @vue/shared's helpers (isFunction, etc.) initialized before vue-router's
  // top-level defineComponent() calls run. Without this the optimized dev
  // chunks crash with "isFunction is not a function" and the app never mounts.
  optimizeDeps: { include: ['vue', 'pinia'], exclude: ['vue-router'] },
  ssr: { noExternal: ['latere-ui'] },
  ssgOptions: {
    includedRoutes: () => ['/', '/install'],
    onBeforePageRender(_address: string, page: string) {
      emptyPage = page;
      return page;
    },
    async onFinished() {
      await writeFile('dist/app.html', emptyPage);
      // The fonts of a drawing, which Excalidraw asks for by name at run time.
      await cp('node_modules/@excalidraw/excalidraw/dist/prod/fonts', 'dist/fonts', { recursive: true });
    },
  },
  server: {
    port: 5173,
    fs: { allow: ['..'] },
    proxy: {
      // WF_PROXY overrides the backend target for dev (default: local wallfacer run on :8080).
      '/api':      { target: wfProxy, changeOrigin: true },
      '/artifact/': wfProxy,
      '/login':    wfProxy,
      '/callback': wfProxy,
      '/logout':   wfProxy,
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    sourcemap: false,
    target: 'es2022',
  },
  test: {
    environment: 'happy-dom',
    globals: false,
    include: ['src/**/*.test.ts', 'tests/**/*.test.ts'],
    setupFiles: ['./tests/setup.ts'],
  },
});
