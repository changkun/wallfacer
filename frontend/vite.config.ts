import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';
import { cp } from 'node:fs/promises';
import { hoverForPointers } from './scripts/hover.ts';
import { textsInLanguage } from './scripts/i18n/plugin.ts';
import { settingsOf } from './scripts/settings.ts';

// Libraries do things that the policy of the pages forbids, and the browser
// reports each try. Some run text as a script to find the global object, and
// Excalidraw names esm.sh as a second place for each of its fonts. It also cuts
// the fonts of an exported drawing with a program that writes its own code. That
// is allowed in a worker, whose file has no policy, but the worker has to be
// built as one to start.
export const withinPolicy = {
  name: 'within-policy',
  transform: (code: string) => (/return this|esm\.sh/.test(code) ? {
    code: code.replace(/(?:new )?Function\((["'])return this\1\)\(\)/g, 'globalThis')
      .replace('`https://esm.sh/', '`${location.origin}/')
      .replace('import("./subset-worker.chunk.js")', 'import("./subset-worker.chunk.js?worker&url").then((m) => ({ WorkerUrl: new URL(m.default, location.href) }))'),
    map: null,
  } : null),
};

// The fonts of a drawing, which Excalidraw asks for by name at run time.
const drawingFonts = {
  name: 'drawing-fonts',
  apply: 'build' as const,
  writeBundle: () => cp('node_modules/@excalidraw/excalidraw/dist/prod/fonts', 'dist/fonts', { recursive: true }),
};

const wfProxy = process.env.WF_PROXY || 'http://localhost:8080';

export default defineConfig({
  css: { postcss: { plugins: [hoverForPointers] } },
  plugins: [textsInLanguage, vue(), withinPolicy, drawingFonts, settingsOf(wfProxy)],
  // Pre-bundle the Vue ecosystem together so esbuild's lazy __esm init keeps
  // @vue/shared's helpers (isFunction, etc.) initialized before vue-router's
  // top-level defineComponent() calls run. Without this the optimized dev
  // chunks crash with "isFunction is not a function" and the app never mounts.
  optimizeDeps: { include: ['vue', 'pinia'], exclude: ['vue-router'] },
  server: {
    port: 5173,
    fs: { allow: ['..'] },
    // The server to talk to. It gets the host of the dev server, because it
    // refuses a change that comes from a page with another one.
    proxy: Object.fromEntries(['/api', '/page/', '/login', '/callback', '/logout']
      .map((path) => [path, { target: wfProxy, changeOrigin: false, ws: path === '/api' }])),
  },
  // Each is started as a module.
  worker: { format: 'es' },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    sourcemap: false,
    target: 'es2022',
  },
  test: {
    environment: 'happy-dom',
    // Nothing moves in a test unless the test asks for it. A script in a page is not run, which
    // happy-dom would report each time.
    environmentOptions: { happyDOM: { settings: { device: { prefersReducedMotion: 'reduce' }, handleDisabledFileLoadingAsSuccess: true } } },
    globals: false,
    include: ['src/**/*.test.ts', 'demo/**/*.test.ts', 'tests/**/*.test.ts', 'scripts/**/*.test.ts'],
    setupFiles: ['./tests/setup.ts'],
  },
});
