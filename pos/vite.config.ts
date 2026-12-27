import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import cascadeLayers from '@csstools/postcss-cascade-layers';
import path from 'path';
import {defineConfig} from 'vite';

export default defineConfig(() => {
  return {
    plugins: [react(), tailwindcss()],
    // Older Ocha firmware can use Chromium before CSS cascade layers were introduced.
    css: { postcss: { plugins: [cascadeLayers()] } },
    build: { target: 'chrome96', cssTarget: 'chrome96' },
    resolve: {
      alias: {
        '@': path.resolve(__dirname, '.'),
      },
    },
    server: {
      host: '0.0.0.0',
      port: 5175,
      proxy: {
        '/api': {
          target: process.env.VITE_DEV_API_PROXY || 'http://backend:8080',
          changeOrigin: true,
        },
      },
       allowedHosts: [
      'pos.badmintonphrae.club',
      'badminton-pos.vibestudio.work'
    ],
      // HMR is disabled in AI Studio via DISABLE_HMR env var.
      // Do not modifyâfile watching is disabled to prevent flickering during agent edits.
      hmr: process.env.DISABLE_HMR !== 'true',
      // Disable file watching when DISABLE_HMR is true to save CPU during agent edits.
      watch: process.env.DISABLE_HMR === 'true' ? null : {},
    },
  };
});
