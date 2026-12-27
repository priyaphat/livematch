import {StrictMode} from 'react';
import {createRoot} from 'react-dom/client';
import App from './App.tsx';
import './index.css';
import { applyPosAppearance, readPosAppearance } from './utils/appearance';
import { installImageFallback } from './imageFallback';

applyPosAppearance(readPosAppearance());
installImageFallback();

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);

if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    void Promise.resolve().then(() => navigator.serviceWorker.register('/sw.js')).catch((error) => {
      console.warn('LiveMatch POS service worker registration failed', error);
    });
  });
}
