// Единственная точка входа в API. Компоненты зовут хуки из api/queries/*, а не fetch и не этот клиент.
import createClient, { type Middleware } from 'openapi-fetch';
import type { paths } from './schema';
import { ApiError } from './errors';

/** 401 на любой запрос (кроме самого входа) ведёт на /login?next=<текущий URL> */
const unauthorized: Middleware = {
  onResponse({ response }) {
    if (response.status !== 401) return;
    const { pathname, search } = window.location;
    if (pathname.startsWith('/login')) return;
    window.location.assign(`/login?next=${encodeURIComponent(pathname + search)}`);
  },
};

export const api = createClient<paths>({ baseUrl: '/api/v1', credentials: 'include' });
api.use(unauthorized);

type FetchResult<T> = { data?: T; error?: unknown; response: Response };

/**
 * Достаёт `data` из ответа openapi-fetch или бросает ApiError с телом `Error { code, message }`.
 * Для 204 возвращает undefined.
 */
export async function unwrap<T>(p: Promise<FetchResult<T>>): Promise<T> {
  const { data, error, response } = await p;
  if (error !== undefined || !response.ok) throw ApiError.from(response.status, error);
  return data as T;
}

/** Скачивание файла: ручки download отдают двоичное тело, его сохраняем через ссылку */
export function downloadUrl(path: string): string {
  return `/api/v1${path}`;
}
