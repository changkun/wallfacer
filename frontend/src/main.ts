import { ViteSSG } from 'vite-ssg';
import { createPinia } from 'pinia';
import App from './App.vue';
import { routes } from './router';
import { isLocal } from './lib/mode';
import { rememberRoute } from './shell/home';
import './styles/tokens.css';
import './styles/palettes.css';
import './styles/base.css';
import './styles/rail.css';
import './styles/topbar.css';
import './styles/dock.css';
import './styles/primitives.css';
import './styles/modal.css';
import './styles/mermaid.css';
import './styles/search.css';
import './styles/prose.css';
import './styles/docs.css';
import './styles/syntax.css';
import './styles/scroll-fade.css';
import './styles/brand.css';
import { vScrollFade } from './lib/scrollFade';

export const createApp = ViteSSG(App, { routes }, ({ app, router, isClient }) => {
  app.use(createPinia());
  app.directive('scrollfade', vScrollFade);

  if (isClient && isLocal) router.afterEach(rememberRoute);
});
