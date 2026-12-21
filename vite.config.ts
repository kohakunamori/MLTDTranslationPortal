import { defineConfig } from 'vite';

export default defineConfig({
  base: './',
  publicDir: 'public',
  oxc: { jsx: { importSource: 'preact' } },
  build: { outDir: '_site', emptyOutDir: true, target: 'es2022', manifest: true },
});
