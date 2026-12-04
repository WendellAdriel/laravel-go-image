<script setup lang="ts">
const frames = [
  { id: '1A', call: 'image.From(r).Upload(form.Avatar)', note: '1600 × 1200 JPEG', kind: 'original' },
  { id: '2A', call: '.Cover(256, 256, image.Center)', note: 'crop to the center square', kind: 'cover' },
  { id: '3A', call: '.Grayscale()', note: 'one modifier per call', kind: 'gray' },
  { id: '4A', call: 'image.Response(img, image.WEBP, image.Quality(80))', note: '256 × 256 WebP', kind: 'output' },
]
</script>

<template>
  <section class="dr-sheet" aria-label="An uploaded photo passing through a chain of modifiers">
    <p class="dr-sheet-label">One upload, four frames</p>
    <div class="dr-strip">
      <figure v-for="frame in frames" :key="frame.id" class="dr-frame" :class="`is-${frame.kind}`">
        <div class="dr-shot" aria-hidden="true">
          <div class="dr-scene">
            <span class="dr-sun" />
            <span class="dr-ridge is-back" />
            <span class="dr-ridge is-front" />
            <span class="dr-lake" />
          </div>
          <span v-if="frame.kind === 'output'" class="dr-badge">WEBP · Q80</span>
        </div>
        <figcaption>
          <span class="dr-frame-id">{{ frame.id }}</span>
          <code>{{ frame.call }}</code>
          <small>{{ frame.note }}</small>
        </figcaption>
      </figure>
    </div>
  </section>
</template>
