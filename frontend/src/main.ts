import { ViteSSG } from 'vite-ssg';
import { createPinia } from 'pinia';
import App from './App.vue';
import { routes } from './router';
import { isLocal } from './lib/mode';
import { rememberRoute } from './shell/home';
import './styles/tokens.css';
import './styles/palettes.css';
import './styles/base.css';
import './styles/animations.css';
import './styles/rail.css';
import './styles/topbar.css';
import './styles/dock.css';
import './styles/primitives.css';
import './styles/board.css';
import './styles/modal.css';
import './styles/analytics.css';
import './styles/settings-page.css';
import './styles/task-detail.css';
import './styles/mermaid.css';
import './styles/diffs.css';
import './styles/multi-turn.css';
import './styles/search.css';
import './styles/explorer.css';
import './styles/spec-mode.css';
import './styles/docs.css';
import './styles/mission.css';
import './styles/agents.css';
import './styles/syntax.css';
import './styles/utilities.css';
import './styles/scroll-fade.css';
import './styles/brand.css';
import { vScrollFade } from './lib/scrollFade';

export const createApp = ViteSSG(App, { routes }, ({ app, router, isClient }) => {
  app.use(createPinia());
  app.directive('scrollfade', vScrollFade);

  if (isClient && isLocal) router.afterEach(rememberRoute);

  // Browser RUM: only enable in cloud mode — that's the only deployment
  // where the backend exposes /v1/telemetry/* (TelemetryProxy). Local-mode
  // binaries (and dev) have no proxy, so initializing here would spam the
  // console with 405s from every OTLP batch.
  if (
    isClient &&
    import.meta.env.PROD &&
    typeof window !== 'undefined' &&
    window.__WALLFACER__?.mode === 'cloud'
  ) {
    // Lazy: otel + zone.js (~130 kB) would otherwise bloat the eager entry
    // chunk for every user, including local mode where telemetry never runs.
    void import('./telemetry').then(({ initTelemetry }) => initTelemetry('wallfacer-spa'));
  }
});
