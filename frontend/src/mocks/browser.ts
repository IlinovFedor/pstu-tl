// MSW в браузере (pnpm dev:mock). Хендлеры подключаются сами: любой handlers/*.ts с экспортом `handlers`.
import type { RequestHandler } from 'msw';
import { setupWorker } from 'msw/browser';

const modules = import.meta.glob<{ handlers: RequestHandler[] }>('./handlers/*.ts', { eager: true });

export const worker = setupWorker(...Object.values(modules).flatMap((m) => m.handlers));
