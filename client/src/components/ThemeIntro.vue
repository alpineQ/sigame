<script setup lang="ts">
import type { ThemeSlide } from '@sigame/shared';

defineProps<{ slide: ThemeSlide }>();
</script>

<template>
  <section :key="slide.number" class="intro" aria-live="polite">
    <h2>{{ slide.round }}</h2>
    <ol class="themes">
      <li v-for="(theme, i) in slide.themes" :key="i" class="panel">{{ theme }}</li>
    </ol>
    <div class="progress">{{ slide.number }} / {{ slide.total }}</div>
  </section>
</template>

<style scoped>
.intro {
  width: 100%;
  max-width: 150vh;
  margin: auto;
  text-align: center;
  color: var(--text);
}
h2 {
  color: var(--gold-2);
  font-size: clamp(22px, 5vmin, 100px);
  overflow-wrap: anywhere;
}
.themes {
  list-style: none;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 2vmin;
  margin: 4vmin 0;
}
li {
  display: grid;
  place-items: center;
  padding: 2vmin;
  min-height: 13vh;
  font-size: clamp(18px, 3.8vmin, 80px);
  font-weight: 800;
  line-height: 1.15;
  overflow-wrap: anywhere;
}
li:last-child:nth-child(odd) {
  grid-column: 1 / -1;
}
.progress {
  color: var(--text-dim);
  font-size: max(16px, 2.6vmin);
  font-weight: 700;
}
@media (max-width: 640px) {
  .themes {
    grid-template-columns: 1fr;
  }
  li {
    min-height: 7vh;
  }
}
@media (prefers-reduced-motion: no-preference) {
  .intro {
    animation: enter 280ms ease-out;
  }
  @keyframes enter {
    from {
      opacity: 0;
      transform: translateY(1vh);
    }
  }
}
</style>
