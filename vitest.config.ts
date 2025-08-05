import { defineConfig } from 'vitest/config';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import sveltePreprocess from 'svelte-preprocess';
import { resolve } from 'node:path';

export default defineConfig({
  plugins: [svelte({ preprocess: sveltePreprocess() })],
  resolve: {
    alias: {
      $lib: resolve(__dirname, 'src/lib'),
      $ui: resolve(__dirname, 'src/ui'),
      $manifest: resolve(__dirname, 'src/manifest')
    }
  },
  test: {
    environment: 'jsdom'
  }
});
