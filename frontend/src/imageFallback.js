export function installImageFallback() {
  const fallback = new URL('/image-unavailable.svg', window.location.origin).href;
  // Resource error events do not bubble. Capture them once for the entire app,
  // including lazy images, dialogs and dynamically refreshed roster rows.
  document.addEventListener('error', (event) => {
    const image = event.target;
    if (!(image instanceof HTMLImageElement)) return;
    if (image.hasAttribute('data-local-fallback')) return;
    if (image.src === fallback || image.currentSrc === fallback) return;
    image.dataset.imageUnavailable = 'true';
    image.title = 'ไม่พบไฟล์ภาพ กรุณาตรวจสอบหรืออัปโหลดใหม่';
    image.removeAttribute('srcset');
    image.src = fallback;
  }, true);
  document.addEventListener('load', (event) => {
    const image = event.target;
    if (!(image instanceof HTMLImageElement) || image.src === fallback) return;
    if (image.dataset.imageUnavailable) {
      delete image.dataset.imageUnavailable;
      if (image.title === 'ไม่พบไฟล์ภาพ กรุณาตรวจสอบหรืออัปโหลดใหม่') image.removeAttribute('title');
    }
  }, true);
}
