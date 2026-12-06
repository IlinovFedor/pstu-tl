// Состав года: список, добавление, правка, удаление, восстановление и история строки.
import { http } from 'msw';
import type { S } from '@/api/types';
import {
  addLogSet,
  change,
  db,
  find,
  hasHoursIn,
  historyOf,
  isService,
  nowIso,
  staffRow,
  yearTeacherData,
  yearTeacherResponse,
  type DbYearTeacher,
} from '../db';
import { API, apiError, boolParam, json, latency, noContent, notFound } from '../http';
import { newId } from '../ids';

const isTeacherJob = (job: S<'Job'>) => job !== 'dispatcher';

function log(kind: 'create' | 'update' | 'delete' | 'restore', row: DbYearTeacher, prev: S<'YearTeacherData'> | null) {
  const name = find(db.users, row.userId)?.name ?? '?';
  addLogSet(kind, row.yearId, [change('yearTeacher', { id: row.id, name }, prev, yearTeacherData(row))]);
}

/** Последняя строка человека в других годах: по году начала, затем по id строки; удалённые тоже */
function latestRow(yearId: string, userId: string): DbYearTeacher | undefined {
  const yearName = (id: string) => find(db.years, id)?.name ?? 0;
  return db.yearTeachers
    .filter((t) => t.userId === userId && t.yearId !== yearId)
    .sort((a, b) => yearName(a.yearId) - yearName(b.yearId) || a.id.localeCompare(b.id))
    .at(-1);
}

/** Ставка есть ровно у преподавателей (описание YearTeacherRequest) */
const wageValid = (job: S<'Job'>, wage: number | null | undefined) =>
  isTeacherJob(job) ? typeof wage === 'number' && wage >= 0 : wage === null || wage === undefined;

function rowOf(params: Record<string, unknown>) {
  const yearId = params.yearId as string;
  if (!find(db.years, yearId)) return { error: notFound('unknownYear') };
  const row = staffRow(yearId, params.userId as string);
  return row ? { row } : { error: notFound('unknownYearTeacher', 'no such person in the year staff') };
}

export const handlers = [
  http.get(`${API}/years/:yearId/users`, async ({ params, request }) => {
    await latency();
    const yearId = params.yearId as string;
    if (!find(db.years, yearId)) return notFound('unknownYear');
    const showDeleted = boolParam(new URL(request.url), 'showDeleted');
    return json(db.yearTeachers.filter((t) => t.yearId === yearId && (showDeleted || !t.deletedAt)).map(yearTeacherResponse));
  }),

  http.post(`${API}/years/:yearId/users`, async ({ params, request }) => {
    await latency();
    const yearId = params.yearId as string;
    if (!find(db.years, yearId)) return notFound('unknownYear');
    const body = (await request.json()) as S<'YearTeacherCreateRequest'>;
    const user = find(db.users, body.userId);
    if (!user) return notFound('unknownUser');
    if (isService(user)) return apiError(400, 'badRequest', 'service user cannot be in the year staff');
    if (staffRow(yearId, user.id)) return apiError(409, 'alreadyInYear', 'person is already in the year staff');
    const latest = latestRow(yearId, user.id);
    const job = body.job ?? latest?.job;
    if (!job) return apiError(400, 'badRequest', 'job is required: the person has no rows in other years');
    if (!isTeacherJob(job) && body.wage !== undefined) return apiError(400, 'badRequest', 'dispatcher has no wage');
    const wage = isTeacherJob(job) ? (body.wage ?? latest?.wage ?? 1) : null;
    if (wage !== null && wage < 0) return apiError(400, 'badRequest', 'wage must be >= 0');
    const row: DbYearTeacher = { id: newId(), yearId, userId: user.id, job, wage, deletedAt: null };
    db.yearTeachers.push(row);
    log('create', row, null);
    return json(yearTeacherResponse(row), 201);
  }),

  http.get(`${API}/years/:yearId/users/:userId`, async ({ params }) => {
    await latency();
    const { row, error } = rowOf(params);
    return row ? json(yearTeacherResponse(row)) : error;
  }),

  http.put(`${API}/years/:yearId/users/:userId`, async ({ params, request }) => {
    await latency();
    const { row, error } = rowOf(params);
    if (!row) return error;
    const body = (await request.json()) as S<'YearTeacherRequest'>;
    if (!wageValid(body.job, body.wage)) return apiError(400, 'badRequest', 'wage is set exactly for teachers');
    if (!isTeacherJob(body.job) && isTeacherJob(row.job) && hasHoursIn(row.yearId, row.userId)) {
      return apiError(409, 'teacherHasHours', 'person has hours in the year records');
    }
    const prev = yearTeacherData(row);
    row.job = body.job;
    row.wage = body.wage ?? null;
    log('update', row, prev);
    return json(yearTeacherResponse(row));
  }),

  http.delete(`${API}/years/:yearId/users/:userId`, async ({ params }) => {
    await latency();
    const { row, error } = rowOf(params);
    if (!row) return error;
    if (row.deletedAt) return apiError(400, 'badRequest', 'already deleted');
    const prev = yearTeacherData(row);
    row.deletedAt = nowIso();
    log('delete', row, prev);
    return noContent();
  }),

  http.post(`${API}/years/:yearId/users/:userId/restore`, async ({ params }) => {
    await latency();
    const { row, error } = rowOf(params);
    if (!row) return error;
    if (!row.deletedAt) return apiError(400, 'badRequest', 'not deleted');
    const prev = yearTeacherData(row);
    row.deletedAt = null;
    log('restore', row, prev);
    return json(yearTeacherResponse(row));
  }),

  http.get(`${API}/years/:yearId/users/:userId/history`, async ({ params }) => {
    await latency();
    const { row, error } = rowOf(params);
    return row ? json(historyOf(row.id)) : error;
  }),
];
