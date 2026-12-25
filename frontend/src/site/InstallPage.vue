<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useHead } from '@unhead/vue';
import AppIcon from '../ui/AppIcon.vue';
import BrandMark from '../ui/BrandMark.vue';
import DefaultLayout from './DefaultLayout.vue';
import InstallCommand from './InstallCommand.vue';
import SystemIcon from './SystemIcon.vue';
import { useT } from '../i18n';
import { useReveal } from './useReveal';
import {
  PLATFORMS,
  RELEASES_URL,
  type Arch,
  archFromUAData,
  archLabel,
  assetName,
  clampArch,
  detectPlatform,
  downloadURL,
  osLabel,
} from './platform';

const t = useT();
useReveal();
useHead({
  title: () => t.value('site.install.title'),
  meta: [{ name: 'description', content: () => t.value('site.install.description') }],
});

const COMMANDS = {
  'wallfacer run': 'run',
  'wallfacer doctor': 'doctor',
  'wallfacer status': 'status',
  'wallfacer spec': 'spec',
  'wallfacer auth login': 'auth',
};
const FLAGS = { '-addr': 'addr', '-no-browser': 'browser', '-data': 'data', '-env-file': 'env', '-log-format': 'log' };

// OS is known synchronously from the UA; arch is refined in onMounted.
const detected = ref(detectPlatform(typeof navigator !== 'undefined' ? navigator.userAgent : ''));
const os = computed(() => detected.value.os);
const arch = computed<Arch>(() => clampArch(os.value, detected.value.arch));
const known = computed(() => os.value !== 'unknown');

// The complementary Mac arch, so an Intel visitor on an Apple-Silicon default
// (or vice versa) can grab the other build without scrolling.
const macAltArch = computed<Arch | null>(() =>
  os.value === 'darwin' ? (arch.value === 'arm64' ? 'amd64' : 'arm64') : null,
);

const recLabel = computed(() => `${osLabel(os.value)} (${archLabel(os.value, arch.value)})`);

onMounted(async () => {
  const uaData = (navigator as unknown as { userAgentData?: { getHighEntropyValues?: (h: string[]) => Promise<{ architecture?: string }> } }).userAgentData;
  if (!uaData?.getHighEntropyValues) return;
  try {
    const hv = await uaData.getHighEntropyValues(['architecture']);
    detected.value = { os: os.value, arch: clampArch(os.value, archFromUAData(hv.architecture, os.value)) };
  } catch {
    // High-entropy hints are best-effort; keep the synchronous default.
  }
});
</script>

<template>
  <DefaultLayout>
    <div class="wallfacer-page">
      <section class="hero hero-compact">
        <div class="hero-container">
          <BrandMark class="wallfacer-hero-icon" :size="48" />
          <h1 class="hero-title" v-html="t('wf.dl.title')"></h1>
          <p class="hero-sub">{{ t('wf.dl.sub') }}</p>
        </div>
      </section>

      <section class="section">
        <div class="section-container install-top">
          <div class="install-rec">
            <div class="install-rec__head">
              <span class="install-rec__glyph" aria-hidden="true">
                <SystemIcon v-if="os !== 'unknown'" :os="os" :size="22" />
                <AppIcon v-else name="download" :size="20" />
              </span>
              <span class="install-rec__eyebrow">
                {{ known ? t('wf.dl.rec.eyebrow', { os: recLabel }) : t('wf.dl.rec.generic') }}
              </span>
            </div>

            <InstallCommand />
            <p class="install-rec__caption" v-html="t('wf.dl.cli.desc')"></p>

            <div class="install-rec__actions" v-if="known">
              <a class="btn lg" :href="downloadURL(os, arch)" target="_blank" rel="noopener">
                {{ t('wf.dl.download', { label: recLabel }) }}
              </a>
              <a v-if="macAltArch" class="install-rec__alt" :href="downloadURL('darwin', macAltArch)" target="_blank" rel="noopener">
                {{ t('wf.dl.alt.mac', { label: archLabel('darwin', macAltArch) }) }} &rarr;
              </a>
            </div>

            <p class="install-rec__note">
              {{ t('wf.dl.latest') }} <a :href="RELEASES_URL" target="_blank" rel="noopener">GitHub</a>.
            </p>
          </div>
        </div>
      </section>

      <section class="section">
        <div class="section-container">
          <span class="section-label">{{ t('wf.dl.all.title') }}</span>
          <p class="install-all__sub">{{ t('wf.dl.all.sub') }}</p>
          <div class="platform-grid">
            <div v-for="p in PLATFORMS" :key="p.id" class="platform-col" :class="{ 'is-detected': p.id === os }">
              <div class="platform-col__head">
                <SystemIcon :os="p.id" />
                <h3>{{ p.label }}</h3>
              </div>
              <a v-for="a in p.archs" :key="a" class="platform-dl" :href="downloadURL(p.id, a)" target="_blank" rel="noopener">
                <span class="platform-dl__arch">{{ archLabel(p.id, a) }}</span>
                <span class="platform-dl__file">{{ assetName(p.id, a) }}</span>
              </a>
            </div>
          </div>
          <p class="install-all__note" v-html="t('wf.dl.all.note')"></p>
        </div>
      </section>

      <section class="section">
        <div class="section-container">
          <span class="section-label">{{ t('wf.dl.prereq.title') }}</span>
          <ul class="setup-list install-prose">
            <li v-html="t('wf.dl.prereq.1')"></li>
            <li v-html="t('wf.dl.prereq.2')"></li>
            <li v-html="t('wf.dl.prereq.3')"></li>
          </ul>
        </div>
      </section>

      <section class="section">
        <div class="section-container">
          <span class="section-label">{{ t('wf.dl.quick.title') }}</span>
          <div class="install-flow">
            <div class="install-flow__step">
              <div class="install-flow__marker">1</div>
              <div class="install-flow__body">
                <h3>{{ t('wf.dl.step1.title') }}</h3>
                <pre><code>wallfacer doctor</code></pre>
                <p v-html="t('wf.dl.step1.desc')"></p>
              </div>
            </div>
            <div class="install-flow__step">
              <div class="install-flow__marker">2</div>
              <div class="install-flow__body">
                <h3>{{ t('wf.dl.step2.title') }}</h3>
                <pre><code>wallfacer run</code></pre>
                <p v-html="t('wf.dl.step2.desc')"></p>
              </div>
            </div>
            <div class="install-flow__step">
              <div class="install-flow__marker">3</div>
              <div class="install-flow__body">
                <h3>{{ t('wf.dl.step3.title') }}</h3>
                <p v-html="t('wf.dl.step3.desc')"></p>
                <ul>
                  <li v-html="t('wf.dl.step3.opt1')"></li>
                  <li v-html="t('wf.dl.step3.opt2')"></li>
                  <li v-html="t('wf.dl.step3.opt3')"></li>
                </ul>
              </div>
            </div>
            <div class="install-flow__step">
              <div class="install-flow__marker">4</div>
              <div class="install-flow__body">
                <h3>{{ t('wf.dl.step4.title') }}</h3>
                <p v-html="t('wf.dl.step4.desc')"></p>
              </div>
            </div>
          </div>
        </div>
      </section>

      <section class="section">
        <div class="section-container">
          <span class="section-label">{{ t('wf.dl.cli.ref.title') }}</span>
          <div class="install-prose install-cliref">
            <table>
              <tbody>
                <tr v-for="(text, command) in COMMANDS" :key="command"><td><code>{{ command }}</code></td><td v-html="t(`wf.dl.cmd.${text}`)"></td></tr>
              </tbody>
            </table>
            <p v-html="t('wf.dl.cli.ref.flags')"></p>
            <table>
              <tbody>
                <tr v-for="(text, flag) in FLAGS" :key="flag"><td><code>{{ flag }}</code></td><td v-html="t(`wf.dl.flag.${text}`)"></td></tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>
    </div>
  </DefaultLayout>
</template>

<style scoped>
.install-top {
  max-width: 840px;
}

/* ===== Recommended panel ===== */
.install-rec {
  border: 1px solid var(--rule-2);
  border-radius: 12px;
  background: var(--bg-card);
  padding: 24px;
  text-align: center;
}
.install-rec__head {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 16px;
  color: var(--accent-ink);
}
.install-rec__glyph {
  display: inline-flex;
  align-items: center;
  justify-content: center;
}
.install-rec__eyebrow {
  font-size: 11px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.08em;
  font-family: var(--font-mono);
}

.install-rec__caption {
  font-size: 12px;
  color: var(--ink-3);
  line-height: 1.6;
  margin: 12px auto 0;
  max-width: 56ch;
}
.install-rec__caption :deep(code) {
  font-family: var(--font-mono);
  font-size: 11px;
  background: var(--bg-sunk);
  padding: 1px 5px;
  border-radius: 4px;
}

.install-rec__actions {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  margin-top: 20px;
  padding-top: 20px;
  border-top: 1px solid var(--rule);
}
.install-rec__alt {
  font-size: 12px;
  color: var(--ink-3);
}
.install-rec__alt:hover { color: var(--ink); }
.install-rec__note {
  font-size: 12px;
  color: var(--ink-3);
  margin-top: 16px;
  font-family: var(--font-mono);
}
.install-rec__note a { color: var(--ink-3); }
.install-rec__note a:hover { color: var(--ink); }

/* ===== All platforms ===== */
.install-all__sub {
  text-align: center;
  font-size: 14px;
  color: var(--ink-2);
  margin-bottom: 24px;
}
.platform-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 16px;
  max-width: 760px;
  margin: 0 auto;
}
.platform-col {
  border: 1px solid var(--rule);
  border-radius: 10px;
  padding: 18px;
  background: var(--bg-card);
}
.platform-col.is-detected { border-color: var(--accent); }
.platform-col__head {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--ink);
  margin-bottom: 12px;
}
.platform-col__head h3 { font-size: 14px; }
.platform-dl {
  display: flex;
  flex-direction: column;
  gap: 1px;
  padding: 8px 10px;
  border-radius: 6px;
  color: var(--ink);
  transition: background 0.15s;
}
.platform-dl + .platform-dl { margin-top: 4px; }
.platform-dl:hover { background: var(--bg-sunk); color: var(--ink); }
.platform-dl__arch { font-size: 13px; font-weight: 500; }
.platform-dl__file {
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--ink-3);
}
.install-all__note {
  text-align: center;
  font-size: 12px;
  color: var(--ink-3);
  line-height: 1.6;
  margin: 24px auto 0;
  max-width: 60ch;
}
.install-all__note :deep(code) {
  font-family: var(--font-mono);
  font-size: 11px;
  background: var(--bg-sunk);
  padding: 1px 5px;
  border-radius: 4px;
}

/* ===== Quick-start flow ===== */
.install-flow {
  max-width: 640px;
  margin: 0 auto;
  position: relative;
  padding-left: 36px;
}
.install-flow::before {
  content: '';
  position: absolute;
  left: 13px;
  top: 12px;
  bottom: 12px;
  width: 1px;
  background: var(--rule-2);
}
.install-flow__step {
  position: relative;
  padding: 8px 0 20px;
}
.install-flow__step:last-child { padding-bottom: 0; }
.install-flow__marker {
  position: absolute;
  left: -36px;
  top: 6px;
  width: 26px;
  height: 26px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-family: var(--font-mono);
  font-size: 12px;
  font-weight: 700;
  color: var(--accent-ink);
  background: var(--bg);
  border: 1px solid var(--rule-2);
  border-radius: 50%;
}
.install-flow__body h3 { font-size: 14px; margin-bottom: 8px; }
.install-flow__body p {
  font-size: 13px;
  color: var(--ink-2);
  line-height: 1.6;
  margin-bottom: 4px;
}
.install-flow__body pre {
  background: var(--bg-sunk);
  border: 1px solid var(--rule-2);
  border-radius: 6px;
  padding: 10px 14px;
  margin: 8px 0;
  overflow-x: auto;
}
.install-flow__body pre code {
  font-family: var(--font-mono);
  font-size: 13px;
  color: var(--ink);
}
.install-flow__body ul { padding-left: 1.4em; margin: 8px 0 0; }
.install-flow__body li {
  font-size: 13px;
  color: var(--ink-2);
  line-height: 1.6;
  margin-bottom: 4px;
}
.install-flow__body :deep(code) {
  font-family: var(--font-mono);
  font-size: 12px;
  background: var(--bg-sunk);
  padding: 1px 5px;
  border-radius: 4px;
}

/* ===== Prose blocks (prerequisites, commands) ===== */
.setup-list { padding-left: 1.5em; }
.setup-list li {
  margin-bottom: 8px;
  color: var(--ink-2);
  font-size: 14px;
  line-height: 1.7;
}
.setup-list :deep(strong) { color: var(--ink); }
.install-prose {
  max-width: 720px;
  margin: 0 auto;
}
.install-cliref > p {
  font-size: 13px;
  color: var(--ink-2);
  margin: 24px 0 8px;
}
.install-cliref :deep(p code),
.install-cliref table :deep(code) {
  font-family: var(--font-mono);
  font-size: 12px;
  white-space: nowrap;
  background: var(--bg-sunk);
  padding: 1px 5px;
  border-radius: 4px;
}
.install-cliref table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}
.install-cliref td {
  text-align: left;
  padding: 7px 10px;
  border-bottom: 1px solid var(--rule);
  color: var(--ink-2);
  vertical-align: top;
}
.install-cliref tr:last-child td { border-bottom: none; }
.install-cliref td:first-child { white-space: nowrap; width: 1%; }

@media (max-width: 640px) {
  .platform-grid { grid-template-columns: 1fr; }
}
</style>
