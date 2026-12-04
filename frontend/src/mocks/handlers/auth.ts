import { http } from 'msw';
import { db, userResponse } from '../db';
import { API, apiError, json, latency, noContent, session } from '../http';

export const handlers = [
  // Без сессии всё, кроме входа, отвечает 401. auth.ts подключается первым (по алфавиту), поэтому ловит всё
  http.all(`${API}/*`, ({ request }) => {
    if (new URL(request.url).pathname === `${API}/auth/login`) return;
    if (!session.get()) return apiError(401, 'codeUnauthorized', 'no session');
  }),
  http.post(`${API}/auth/login`, async ({ request }) => {
    await latency();
    const { login, password } = (await request.json()) as { login: string; password: string };
    const u = db.users.find((x) => x.login === login.trim().toLowerCase());
    if (!u || u.deletedAt || !u.password || u.password !== password) {
      return apiError(401, 'codeUnauthorized', 'wrong login or password');
    }
    session.set(u.id);
    db.meId = u.id;
    return json(userResponse(u));
  }),
  http.post(`${API}/auth/logout`, () => {
    session.set(null);
    return noContent();
  }),
  http.get(`${API}/auth/me`, async () => {
    await latency();
    const u = db.users.find((x) => x.id === session.get());
    if (!u) return apiError(401, 'codeUnauthorized', 'no session');
    db.meId = u.id;
    return json(userResponse(u));
  }),
];
