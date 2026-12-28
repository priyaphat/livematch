<script>
// Keep network slots free for actions, search and realtime events.
const waiting = new Set();
let loading = 0;

function drain() {
  while (loading < 3 && waiting.size) {
    const next = waiting.values().next().value;
    waiting.delete(next);
    next();
  }
}

function schedule(image, url) {
  let started = false;
  let disposed = false;
  let observer;
  const finish = () => {
    if (!started) return;
    started = false;
    loading--;
    image.removeEventListener('load', finish);
    image.removeEventListener('error', finish);
    queueMicrotask(drain);
  };
  const start = () => {
    if (disposed) return;
    observer?.disconnect();
    started = true;
    loading++;
    image.addEventListener('load', finish);
    image.addEventListener('error', finish);
    image.setAttribute('fetchpriority', 'low');
    image.src = url;
  };
  if (typeof IntersectionObserver === 'undefined') start();
  else {
    observer = new IntersectionObserver(([entry]) => {
      if (disposed || started) return;
      if (!entry.isIntersecting) { waiting.delete(start); return; }
      waiting.add(start);
      drain();
    }, { rootMargin: '120px' });
    observer.observe(image);
  }
  return () => {
    disposed = true;
    observer?.disconnect();
    waiting.delete(start);
    finish();
    image.removeAttribute('src');
  };
}
</script>

<script setup>
import { ref, watchPostEffect } from 'vue'
const props = defineProps({ src: String })
const image = ref(null)
watchPostEffect(cleanup => {
  if (!image.value || !props.src) return
  const url = props.src.startsWith('/api/member-avatar/')
    ? props.src + (props.src.includes('?') ? '&' : '?') + 'thumb=1' : props.src
  cleanup(schedule(image.value, url))
})
</script>

<template>
  <img :key="src" ref="image" decoding="async" />
</template>
