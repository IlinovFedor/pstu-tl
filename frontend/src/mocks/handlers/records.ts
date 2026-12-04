import { http } from 'msw';
import type { RecordRequest } from '@/api/types';
import { addLogSet, change, db, find, historyOf, isTeacher, nowIso, recordData, recordName, recordResponse, type DbRecord } from '../db';
import { newId } from '../ids';
import { API, apiError, boolParam, json, latency, noContent, notFound } from '../http';

type BatchBody = {
  recordIds: string[];
  assignTeacherId?: string;
  assignIsExtra?: boolean;
  clearTeachers?: boolean;
  setFlagged?: boolean;
};

/** Проверка тела записи — только то, что в описаниях схемы ведёт к 404 */
function checkRecord(body: RecordRequest) {
  if (!find(db.disciplines, body.disciplineId)) return notFound('codeUnknownDiscipline');
  for (const g of body.groups) if (!find(db.groups, g.groupId)) return notFound('codeUnknownGroup');
  for (const t of body.teachers) {
    const u = find(db.users, t.teacherId);
    if (!u || !isTeacher(u)) return notFound('codeTeacherNotFound');
  }
  if (body.classroomId && !find(db.classrooms, body.classroomId)) return notFound('codeUnknownClassroom');
  return null;
}

const strip = (b: RecordRequest): RecordRequest => ({
  ...b,
  teachers: b.teachers.map(({ teacherId, hours, isExtra }) => ({ teacherId, hours, isExtra })),
});

const recordChange = (r: DbRecord, prev: ReturnType<typeof recordData> | null) =>
  change('record', { id: r.id, name: recordName(r) }, prev, recordData(r));

export const handlers = [
  // batch раньше /records/:recordId, иначе совпадёт с ним
  http.put(`${API}/records/batch`, async ({ request }) => {
    await latency();
    const b = (await request.json()) as BatchBody;
    if (!b.recordIds?.length) return apiError(400, 'codeBadRequest', 'recordIds is empty');
    if (b.assignTeacherId === undefined && !b.clearTeachers && b.setFlagged === undefined)
      return apiError(400, 'codeBadRequest', 'nothing to do');
    if (b.assignTeacherId && b.clearTeachers) return apiError(400, 'codeBadRequest', 'assign and clear together');
    if (b.assignTeacherId) {
      const u = find(db.users, b.assignTeacherId);
      if (!u || !isTeacher(u)) return notFound('codeTeacherNotFound');
    }
    const recs = [...new Set(b.recordIds)].map((id) => find(db.records, id));
    if (recs.some((r) => !r)) return notFound('codeUnknownRecord');
    if (new Set(recs.map((r) => r!.yearId)).size > 1) return apiError(400, 'codeBadRequest', 'records from different years');
    const changes = [];
    for (const r of recs as DbRecord[]) {
      const prev = recordData(r);
      if (b.assignTeacherId) r.teachers = [{ teacherId: b.assignTeacherId, hours: r.hours, isExtra: !!b.assignIsExtra }];
      if (b.clearTeachers) r.teachers = [];
      if (b.setFlagged !== undefined) r.flagged = b.setFlagged;
      if (JSON.stringify(prev) !== JSON.stringify(recordData(r))) changes.push(recordChange(r, prev));
    }
    const logSet = changes.length ? addLogSet('batchEdit', recs[0]!.yearId, changes) : null;
    return json({ logSet });
  }),

  http.get(`${API}/years/:yearId/records`, async ({ params, request }) => {
    await latency();
    const showDeleted = boolParam(new URL(request.url), 'showDeleted');
    const list = db.records.filter((r) => r.yearId === params.yearId && (showDeleted || !r.deletedAt));
    return json(list.map(recordResponse));
  }),

  http.post(`${API}/years/:yearId/records`, async ({ params, request }) => {
    await latency();
    const yearId = params.yearId as string;
    if (!find(db.years, yearId)) return notFound('codeUnknownYear');
    const body = strip((await request.json()) as RecordRequest);
    const bad = checkRecord(body);
    if (bad) return bad;
    const r: DbRecord = { ...body, id: newId(), yearId, deletedAt: null };
    db.records.push(r);
    addLogSet('create', yearId, [recordChange(r, null)]);
    return json(recordResponse(r), 201);
  }),

  http.get(`${API}/records/:recordId`, async ({ params }) => {
    await latency();
    const r = find(db.records, params.recordId as string);
    return (r ? json(recordResponse(r)) : notFound('codeUnknownRecord'));
  }),

  http.put(`${API}/records/:recordId`, async ({ params, request }) => {
    await latency();
    const r = find(db.records, params.recordId as string);
    if (!r) return notFound('codeUnknownRecord');
    const body = strip((await request.json()) as RecordRequest);
    const bad = checkRecord(body);
    if (bad) return bad;
    const prev = recordData(r);
    Object.assign(r, body);
    addLogSet('update', r.yearId, [recordChange(r, prev)]);
    return json(recordResponse(r));
  }),

  http.delete(`${API}/records/:recordId`, async ({ params }) => {
    await latency();
    const r = find(db.records, params.recordId as string);
    if (!r) return notFound('codeUnknownRecord');
    if (r.deletedAt) return apiError(400, 'codeBadRequest', 'already deleted');
    const prev = recordData(r);
    r.deletedAt = nowIso();
    addLogSet('delete', r.yearId, [recordChange(r, prev)]);
    return noContent();
  }),

  http.post(`${API}/records/:recordId/restore`, async ({ params }) => {
    await latency();
    const r = find(db.records, params.recordId as string);
    if (!r) return notFound('codeUnknownRecord');
    if (!r.deletedAt) return apiError(400, 'codeBadRequest', 'not deleted');
    const prev = recordData(r);
    r.deletedAt = null;
    addLogSet('restore', r.yearId, [recordChange(r, prev)]);
    return json(recordResponse(r));
  }),

  http.get(`${API}/records/:recordId/history`, async ({ params }) => {
    await latency();
    const r = find(db.records, params.recordId as string);
    return (r ? json(historyOf(r.id)) : notFound('codeUnknownRecord'));
  }),
];
