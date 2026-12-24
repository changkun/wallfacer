import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';
import { writeFile } from 'node:fs/promises';

// The page without anything rendered into it, as the last step of the build
// writes it. The server hands it out for every address that was not rendered in
// advance: the console, whole, and the website's own pages behind a sign-in.
let emptyPage = '';

const wfProxy = process.env.WF_PROXY || 'http://localhost:8080';

export default defineConfig({
  plugins: [vue()],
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
    onFinished: () => writeFile('dist/app.html', emptyPage),
  },
  server: {
    port: 5173,
    fs: { allow: ['..'] },
    proxy: {
      // WF_PROXY overrides the backend target for dev (default: local wallfacer run on :8080).
      '/api':      { target: wfProxy, changeOrigin: true },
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
