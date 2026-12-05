import { fileURLToPath, URL } from 'node:url';
import { defineConfig, loadEnv } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import { tanstackRouter } from '@tanstack/router-plugin/vite';

// .env и .env.local в корне репозитория: оттуда же порт берёт бэкенд (task backend:dev)
const repoRoot = fileURLToPath(new URL('..', import.meta.url));

export default defineConfig(({ command, mode }) => {
  const env = { ...loadEnv(mode, repoRoot, ''), ...process.env };
  // pnpm dev: настоящий бэкенд по прокси; pnpm dev:mock: MSW в браузере, прокси не используется
  const needsBackend = command === 'serve' && env.VITE_MOCK !== '1';
  if (needsBackend && !env.HTTP_PORT) {
    throw new Error('HTTP_PORT is required: set it in .env at the repository root');
  }
  return {
    plugins: [tanstackRouter({ target: 'react', autoCodeSplitting: true }), react(), tailwindcss()],
    build: { chunkSizeWarningLimit: 1000 },
    resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
    server: needsBackend ? { proxy: { '/api/v1': `http://localhost:${env.HTTP_PORT}` } } : {},
  };
});
