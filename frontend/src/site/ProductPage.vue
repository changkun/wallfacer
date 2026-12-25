<script setup lang="ts">
import { useHead } from '@unhead/vue';
import DefaultLayout from './DefaultLayout.vue';
import HarnessLogo from '../harness/HarnessLogo.vue';
import HeroSim from './HeroSim.vue';
import AutonomySpectrum from './AutonomySpectrum.vue';
import { harnessLabel } from '../harness/harness';
import { useT } from '../i18n';
import InstallCommand from './InstallCommand.vue';
import SystemIcon from './SystemIcon.vue';
import { PLATFORMS, RELEASES_URL } from './platform';
import { useReveal } from './useReveal';

const t = useT();
useReveal();

const harnesses = ['claude', 'codex', 'cursor', 'opencode', 'pi'];
const pictures = ['overview-kanban', 'overview-spec', 'oversight1', 'usage'];
useHead({ title: 'Wallfacer', meta: [{ name: 'description', content: () => t.value('site.home.description') }] });
</script>

<template>
  <DefaultLayout>
    <div class="wallfacer-page">
      <section class="product-hero">
        <div class="hero-aura" aria-hidden="true" />
        <div class="hero-grid" aria-hidden="true" />
        <div class="section-container">
          <div class="product-hero-text">
            <span class="hero-eyebrow">{{ t('wf.hero.eyebrow') }}</span>
            <h1 v-html="t('wf.hero.title')"></h1>
            <p>{{ t('wf.hero.sub') }}</p>
          </div>
          <HeroSim class="product-hero-sim" />
          <div class="download-row">
            <div class="download-icons">
              <a v-for="p in PLATFORMS" :key="p.id" :href="RELEASES_URL" class="download-icon-btn" target="_blank" rel="noopener" :title="p.label" :aria-label="p.label">
                <SystemIcon :os="p.id" />
              </a>
            </div>
            <span class="download-or">{{ t('wf.download.or') }}</span>
            <InstallCommand />
          </div>
          <div class="hero-harness-strip">
            <span class="hero-harness-label">{{ t('wf.harness.label') }}</span>
            <span v-for="h in harnesses" :key="h" class="hero-harness-item" :title="harnessLabel(h)">
              <HarnessLogo :harness="h" :size="18" />
            </span>
          </div>
        </div>
      </section>

      <section class="section">
        <div class="section-container">
          <span class="section-label">{{ t('wf.why.label') }}</span>
          <div class="why-intro">
            <p v-html="t('wf.why.intro')"></p>
          </div>
          <div class="cap-grid">
            <div v-for="n in 6" :key="n" class="cap-item">
              <h3>{{ t(`wf.feat.${n}.title`) }}</h3>
              <p>{{ t(`wf.feat.${n}.desc`) }}</p>
            </div>
          </div>
        </div>
      </section>

      <section class="section section--spectrum">
        <div class="section-container">
          <span class="section-label">{{ t('wf.spectrum.label') }}</span>
          <h2 class="spectrum-heading">{{ t('wf.spectrum.title') }}</h2>
          <p class="spectrum-subline">{{ t('wf.spectrum.sub') }}</p>
          <AutonomySpectrum />
        </div>
      </section>

      <section class="section">
        <div class="section-container">
          <span class="section-label">{{ t('wf.how.label') }}</span>
          <ol class="timeline">
            <li v-for="n in 4" :key="n" class="timeline-item">
              <div class="timeline-marker" aria-hidden="true">{{ n }}</div>
              <div class="timeline-content">
                <h3>{{ t(`wf.how.${n}.title`) }}</h3>
                <p>{{ t(`wf.how.${n}.desc`) }}</p>
              </div>
            </li>
          </ol>
        </div>
      </section>

      <section class="section">
        <div class="section-container">
          <span class="section-label">{{ t('wf.tour.label') }}</span>
          <div v-for="(picture, i) in pictures" :key="picture" class="tour-item" :class="{ 'tour-item-reverse': i % 2 }">
            <div class="tour-text">
              <h2>{{ t(`wf.tour.${i + 1}.title`) }}</h2>
              <p v-html="t(`wf.tour.${i + 1}.desc`)"></p>
            </div>
            <div class="tour-screenshot">
              <img :src="`/static/${picture}.png`" :alt="t(`wf.tour.${i + 1}.alt`)" class="shot--light" loading="lazy">
              <img :src="`/static/${picture}-dark.png`" :alt="t(`wf.tour.${i + 1}.alt`)" class="shot--dark" loading="lazy">
            </div>
          </div>
        </div>
      </section>

      <section class="section">
        <div class="section-container">
          <span class="section-label">{{ t('wf.harness.label') }}</span>
          <h2 class="harness-heading">{{ t('wf.harness.title') }}</h2>
          <p class="harness-sub">{{ t('wf.harness.sub') }}</p>
          <div class="harness-row">
            <div v-for="h in harnesses" :key="h" class="harness-card">
              <HarnessLogo :harness="h" :size="42" color />
              <span class="harness-card__name">{{ harnessLabel(h) }}</span>
            </div>
          </div>
        </div>
      </section>

      <section class="section">
        <div class="section-container">
          <span class="section-label">{{ t('wf.cap.label') }}</span>
          <div class="cap-grid">
            <div v-for="n in 6" :key="n" class="cap-item">
              <h3>{{ t(`wf.cap.${n}.title`) }}</h3>
              <p>{{ t(`wf.cap.${n}.desc`) }}</p>
            </div>
          </div>
        </div>
      </section>
    </div>
  </DefaultLayout>
</template>

<style scoped>
/* Indigo-on-zinc landing: airy rhythm, big display type, one animated
   product simulation as the hero visual, glow auras instead of borders.
   Scoped to .wallfacer-page so other pages keep the shared styles. */

.section {
  padding: 80px 0;
}
.product-hero {
  position: relative;
  padding: 84px 0 36px;
  overflow: hidden;
}

/* Hero backdrop: radial indigo aura + fading dot grid. */
.hero-aura {
  position: absolute;
  inset: -20% -10% auto;
  height: 75%;
  background:
    radial-gradient(ellipse 60% 55% at 50% 12%, var(--accent-glow) 0%, transparent 70%);
  pointer-events: none;
}
.hero-grid {
  position: absolute;
  inset: 0 0 30%;
  background-image: radial-gradient(var(--grid-color) 1px, transparent 1px);
  background-size: 22px 22px;
  -webkit-mask-image: linear-gradient(to bottom, rgba(0, 0, 0, 0.9), transparent 85%);
  mask-image: linear-gradient(to bottom, rgba(0, 0, 0, 0.9), transparent 85%);
  pointer-events: none;
}
.product-hero .section-container { position: relative; }

.hero-eyebrow {
  display: inline-block;
  margin-bottom: 18px;
  font-family: var(--font-mono);
  font-size: 11px;
  font-weight: 500;
  letter-spacing: 0.18em;
  text-transform: uppercase;
  color: var(--accent-ink);
}

.product-hero-text {
  margin-bottom: 44px;
}
.product-hero-text :deep(h1) {
  font-family: var(--font-sans);
  font-size: clamp(2.2rem, 5.5vw, 3.8rem);
  font-weight: 700;
  letter-spacing: -0.03em;
  line-height: 1.04;
}
.product-hero-text :deep(p) {
  font-size: clamp(1rem, 2.2vw, 1.2rem);
  color: var(--ink-2);
  text-wrap: balance;
  margin: 18px auto 0;
  line-height: 1.5;
}

.product-hero-sim {
  max-width: 860px;
  margin: 0 auto 40px;
}

/* Harness mini-strip under the install row. */
.hero-harness-strip {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 18px;
  margin-top: 34px;
}
.hero-harness-label {
  font-family: var(--font-mono);
  font-size: 10px;
  letter-spacing: 0.14em;
  text-transform: uppercase;
  color: var(--ink-3);
  margin-right: 6px;
}
.hero-harness-item { display: inline-flex; color: var(--ink-3); }

/* Autonomy spectrum section */
.section--spectrum {
  background:
    radial-gradient(ellipse 50% 60% at 50% 100%, var(--accent-glow) 0%, transparent 70%),
    var(--bg-card);
  border-top: 1px solid var(--rule);
  border-bottom: 1px solid var(--rule);
}
.spectrum-heading {
  margin: 12px 0 8px;
  font-family: var(--font-sans);
  font-size: clamp(1.9rem, 3.5vw, 2.6rem);
  font-weight: 600;
  letter-spacing: -0.02em;
  text-align: center;
}
.spectrum-subline {
  margin: 0 auto 44px;
  max-width: 52ch;
  text-align: center;
  text-wrap: balance;
  color: var(--ink-2);
  line-height: 1.6;
}

/* Frameless, floating product imagery (no border) */
.tour-screenshot :deep(img) {
  border: none;
  border-radius: 16px;
  box-shadow: 0 40px 90px -28px var(--accent-glow-strong, rgba(0, 0, 0, 0.28)),
    0 10px 28px rgba(9, 9, 18, 0.08);
}

/* Larger section headlines */
.harness-heading {
  margin: 12px 0 8px;
  font-family: var(--font-sans);
  font-size: clamp(1.9rem, 3.5vw, 2.6rem);
  font-weight: 600;
  letter-spacing: -0.02em;
  text-align: center;
}
.harness-sub {
  margin: 0 auto 44px;
  max-width: 48ch;
  text-align: center;
  text-wrap: balance;
  color: var(--ink-2);
  line-height: 1.6;
}

/* Logos float in a row — no cards, no borders */
.harness-row {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  align-items: flex-end;
  gap: 36px 56px;
}
.harness-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
  padding: 0;
  border: none;
  background: none;
  transition: transform 0.2s ease;
}
.harness-card:hover {
  transform: translateY(-4px);
}
.harness-card__name {
  font-size: 13px;
  font-weight: 500;
  color: var(--ink-2);
  letter-spacing: 0.01em;
}

/* Capability cards get a hover lift + glow. */
.cap-grid :deep(.cap-item),
.cap-grid .cap-item {
  border-radius: 12px;
  padding: 18px 18px 14px;
  transition: transform 0.2s ease, box-shadow 0.2s ease, background 0.2s ease;
}
.cap-grid .cap-item:hover {
  background: var(--bg-card);
  transform: translateY(-3px);
  box-shadow: 0 12px 32px -12px var(--accent-glow-strong), var(--sh-2);
}

@media (prefers-reduced-motion: reduce) {
  .harness-card,
  .cap-grid .cap-item {
    transition: none;
  }
}
</style>
