// Помощники хендлеров мока. Каждый файл handlers/*.ts экспортирует `handlers` — browser.ts подхватит его сам.
import { delay, HttpResponse } from 'msw';
import type { ErrorCode } from '@/api/types';
import { db, find } from './db';

export const API = '/api/v1';

/** Небольшая задержка, чтобы на экране были видны состояния загрузки */
export const latency = () => delay(120);

export function json<T>(body: T, status = 200) {
  return HttpResponse.json(body as never, { status });
}

export function noContent() {
  return new HttpResponse(null, { status: 204 });
}

export function apiError(status: number, code: ErrorCode, message?: string, extra: Record<string, unknown> = {}) {
  return HttpResponse.json({ code, message, ...extra }, { status });
}

export const notFound = (code: ErrorCode = 'codeBadRequest', message = 'not found') => apiError(404, code, message);

export const boolParam = (url: URL, name: string): boolean | undefined => {
  const v = url.searchParams.get(name);
  return v === null ? undefined : v === 'true';
};

/** 404 codeUnknownYear, если года нет */
export function yearOr404(yearId: string) {
  return find(db.years, yearId) ?? null;
}

// ---------- сессия ----------
// Сессия мока живёт в localStorage: так `pnpm shots` и обновление страницы не выкидывают на /login.
const SESSION_KEY = 'mock-session';
export const session = {
  get: () => localStorage.getItem(SESSION_KEY) ?? db.meId,
  set: (userId: string | null) => localStorage.setItem(SESSION_KEY, userId ?? ''),
};
