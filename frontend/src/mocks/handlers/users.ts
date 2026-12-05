// Мутации, пароли и история пользователей. GET-список — в handlers/common.ts.
import { http } from 'msw';
import type { S } from '@/api/types';
import { addLogSet, change, db, find, historyOf, isTeacher, userResponse, type DbUser } from '../db';
import { API, apiError, json, latency, noContent, notFound } from '../http';
import { newId } from '../ids';

const data = ({ id: _id, password: _password, hasPassword: _has, ...rest }: DbUser) => ({ ...rest });

const log = (op: 'create' | 'update' | 'delete' | 'restore', u: DbUser, prev: unknown) =>
  addLogSet(op, null, [change('user', { id: u.id, name: u.name }, prev, data(u))]);

const missing = () => notFound('codeUnknownUser');
const normalizeName = (s: string) => s.trim().replace(/\s+/g, ' ');
const loginTaken = (login: string, id?: string) => db.users.some((u) => u.login === login && u.id !== id);

/** Грубая транслитерация «Архипов А. В.» → arkhipov.av */
const letters: Record<string, string> = {
  а: 'a', б: 'b', в: 'v', г: 'g', д: 'd', е: 'e', ё: 'e', ж: 'zh', з: 'z', и: 'i', й: 'i', к: 'k', л: 'l', м: 'm',
  н: 'n', о: 'o', п: 'p', р: 'r', с: 's', т: 't', у: 'u', ф: 'f', х: 'kh', ц: 'ts', ч: 'ch', ш: 'sh', щ: 'shch',
  ы: 'y', ъ: 'ie', э: 'e', ю: 'iu', я: 'ia',
};

function makeLogin(name: string) {
  const [last, ...initials] = name.toLowerCase().split(/[\s.]+/).filter(Boolean);
  const tr = (s: string) => [...s].map((c) => letters[c] ?? (/[a-z0-9]/.test(c) ? c : '')).join('');
  const base = [tr(last ?? ''), tr(initials.join(''))].filter(Boolean).join('.') || 'user';
  let login = base;
  for (let n = 2; loginTaken(login); n++) login = `${base}${n}`;
  return login;
}

/** «Система» только читается: любая правка - 400 */
const readOnly = () => apiError(400, 'codeBadRequest', 'system user is read-only');

function toggle(id: string, deletedAt: string | null) {
  const u = find(db.users, id);
  if (!u) return null;
  const prev = data(u);
  u.deletedAt = deletedAt;
  log(deletedAt ? 'delete' : 'restore', u, prev);
  return u;
}

export const handlers = [
  http.post(`${API}/users/reset-passwords`, async ({ request }) => {
    await latency();
    const { userIds } = (await request.json()) as { userIds: string[] };
    const ids = [...new Set(userIds)];
    const users = ids.map((id) => find(db.users, id));
    if (users.some((u) => !u)) return missing();
    if (!ids.length || users.some((u) => u!.deletedAt || u!.role === 'admin' || u!.role === 'system')) return apiError(400, 'codeBadRequest');
    return json(
      (users as DbUser[]).map((u) => {
        u.password = Math.random().toString(36).slice(2, 10);
        u.hasPassword = true;
        return { ...userResponse(u), password: u.password };
      }),
    );
  }),
  http.post(`${API}/users`, async ({ request }) => {
    await latency();
    const body = (await request.json()) as S<'UserCreateRequest'>;
    const name = normalizeName(body.name);
    const login = body.login ?? makeLogin(name);
    if (body.role === 'admin' || body.role === 'system') return apiError(400, 'codeBadRequest', 'role is not assignable');
    if (loginTaken(login)) return apiError(409, 'codeDuplicateLogin', `login ${login} is taken`);
    const u: DbUser = {
      id: newId(),
      name,
      login,
      role: body.role,
      departmentId: body.departmentId,
      wage: body.wage,
      deletedAt: null,
      hasPassword: !!body.password,
      password: body.password ?? null,
    };
    db.users.push(u);
    log('create', u, null);
    return json(userResponse(u), 201);
  }),
  http.put(`${API}/users/:id`, async ({ params, request }) => {
    await latency();
    const u = find(db.users, params.id as string);
    if (!u) return missing();
    if (u.role === 'system') return readOnly();
    const body = (await request.json()) as S<'UserRequest'>;
    if (body.role === 'system') return apiError(400, 'codeBadRequest', 'role is not assignable');
    if (body.role === 'admin' && u.role !== 'admin') return apiError(400, 'codeBadRequest', 'admin role is not assignable');
    if (loginTaken(body.login, u.id)) return apiError(409, 'codeDuplicateLogin', `login ${body.login} is taken`);
    const hasHours = db.records.some((r) => r.teachers.some((t) => t.teacherId === u.id));
    if (isTeacher(u) && body.role === 'dispatcher' && hasHours) {
      return apiError(409, 'codeTeacherHasHours', 'user has hours in records');
    }
    const prev = data(u);
    Object.assign(u, { ...body, name: normalizeName(body.name) });
    log('update', u, prev);
    return json(userResponse(u));
  }),
  http.delete(`${API}/users/:id`, async ({ params }) => {
    await latency();
    if (find(db.users, params.id as string)?.role === 'system') return readOnly();
    return toggle(params.id as string, new Date().toISOString()) ? noContent() : missing();
  }),
  http.post(`${API}/users/:id/restore`, async ({ params }) => {
    await latency();
    if (find(db.users, params.id as string)?.role === 'system') return readOnly();
    const u = toggle(params.id as string, null);
    return u ? json(userResponse(u)) : missing();
  }),
  http.post(`${API}/users/:id/change-password`, async ({ params, request }) => {
    await latency();
    const u = find(db.users, params.id as string);
    if (!u) return missing();
    if (u.role === 'system') return readOnly();
    const { newPassword } = (await request.json()) as { newPassword: string };
    if (!newPassword) return apiError(400, 'codeBadRequest');
    u.password = newPassword;
    u.hasPassword = true;
    return json(userResponse(u));
  }),
  http.get(`${API}/users/:id/history`, async ({ params }) => {
    await latency();
    return find(db.users, params.id as string) ? json(historyOf(params.id as string)) : missing();
  }),
];
