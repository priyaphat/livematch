import { type ImgHTMLAttributes, useLayoutEffect, useRef } from 'react';

// Keep network slots free for actions, search and realtime events.
const waiting = new Set<() => void>();
let loading = 0;

function drain() {
  while (loading < 3 && waiting.size) {
    const next = waiting.values().next().value!;
    waiting.delete(next);
    next();
  }
}

function schedule(image: HTMLImageElement, url: string) {
  let started = false;
  let disposed = false;
  let observer: IntersectionObserver | undefined;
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
    observer = new IntersectionObserver(
      ([entry]) => {
        if (disposed || started) return;
        if (!entry.isIntersecting) {
          waiting.delete(start);
          return;
        }
        waiting.add(start);
        drain();
      },
      { rootMargin: '120px' },
    );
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

export function ListImage({
  src,
  loading: _loading,
  ...props
}: ImgHTMLAttributes<HTMLImageElement>) {
  const image = useRef<HTMLImageElement>(null);
  useLayoutEffect(() => {
    if (!src || !image.current) return;
    const url =
      src.startsWith('/api/tournament/files/') ||
      src.startsWith('/api/public-tournament/files/')
        ? src + (src.includes('?') ? '&' : '?') + 'thumb=1'
        : src;
    return schedule(image.current, url);
  }, [src]);
  return <img key={src} {...props} decoding="async" ref={image} />;
}
