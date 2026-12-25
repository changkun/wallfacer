<script setup lang="ts">
import { useHead } from '@unhead/vue';
import DefaultLayout from './DefaultLayout.vue';
import { useT } from '../i18n';

const t = useT();
// The server cannot know that no page has the address, and answers with 200.
useHead({
  title: () => `${t.value('site.missing.title')} | Wallfacer`,
  meta: [{ name: 'robots', content: 'noindex' }],
});
</script>

<template>
  <DefaultLayout>
    <section class="missing">
      <h1>{{ t('site.missing.title') }}</h1>
      <p>{{ t('site.missing.text') }}</p>
      <router-link to="/" class="btn lg">{{ t('site.missing.home') }}</router-link>
    </section>
  </DefaultLayout>
</template>

<style scoped>
.missing {
  padding: 120px 20px;
  text-align: center;
}
.missing p {
  margin: 16px 0 24px;
  color: var(--ink-2);
}
</style>
