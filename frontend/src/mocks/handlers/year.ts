// Годы (мутации и история), автозаполнение, автоудаление и сравнение.
import { http } from 'msw';
import type { LogChange, S } from '@/api/types';
import { addLogSet, change, clone, db, find, historyOf, isTeacherIn, nowIso, recordData, recordName, recordResponse, ref, type DbRecord } from '../db';
import { KIND, newId, seedId, SEED } from '../ids';
import { API, apiError, json, latency, noContent, notFound } from '../http';

type Year = S<'YearResponse'>;

// строка «убрана» для сравнения: дисциплина 7 в прошлом году шла и во 2 семестре
const sample = db.records.find((r) => r.yearId === SEED.yearPrev && r.disciplineId === seedId(KIND.discipline, 7));
if (sample) db.records.push({ ...clone(sample), id: seedId(KIND.record, 900), term: 2 });

const yearRef = (y: Year) => ({ id: y.id, name: String(y.name) });
const yearData = ({ id: _id, ...data }: Year): S<'YearData'> => clone(data);
const logYear = (kind: S<'LogSetKind'>, y: Year, prev: S<'YearData'> | null) =>
  addLogSet(kind, y.id, [change('year', yearRef(y), prev, yearData(y))]);

function toggle(id: string, deleted: boolean) {
  const y = find(db.years, id);
  if (!y) return notFound('unknownYear');
  if (!!y.deletedAt === deleted) return apiError(400, 'badRequest');
  const prev = yearData(y);
  y.deletedAt = deleted ? nowIso() : null;
  logYear(deleted ? 'delete' : 'restore', y, prev);
  return deleted ? noContent() : json(clone(y));
}

/** По чему мок сопоставляет записи двух лет */
const matchKey = (r: DbRecord) =>
  [r.disciplineId, r.term, r.recordType, r.subgroup, ...[...r.groups].sort()].join('|');

const alive = (yearId: string) => db.records.filter((r) => r.yearId === yearId && !r.deletedAt);

function apply(kind: 'autofill' | 'autoremove', yearId: string, next: (r: DbRecord) => DbRecord['teachers'] | null) {
  const changes: LogChange[] = [];
  for (const r of alive(yearId)) {
    const teachers = next(r);
    if (!teachers || JSON.stringify(teachers) === JSON.stringify(r.teachers)) continue;
    const prev = recordData(r);
    r.teachers = teachers;
    changes.push(change('record', { id: r.id, name: recordName(r) }, prev, recordData(r)));
  }
  return changes.length ? json(addLogSet(kind, yearId, changes)) : noContent();
}

function diffSide(records: DbRecord[]) {
  const ids = [...new Set(records.flatMap((r) => r.teachers.map((t) => t.teacherId)))];
  return {
    hours: records.reduce((s, r) => s + r.hours, 0),
    teachers: ids.map((id) => ({ id, name: find(db.users, id)?.name ?? '?' })),
  };
}

export const handlers = [
  http.post(`${API}/years`, async ({ request }) => {
    await latency();
    const y: Year = { ...((await request.json()) as S<'YearRequest'>), id: newId(), deletedAt: null };
    db.years.push(y);
    logYear('create', y, null);
    return json(clone(y), 201);
  }),
  http.put(`${API}/years/:yearId`, async ({ params, request }) => {
    await latency();
    const y = find(db.years, params.yearId as string);
    if (!y) return notFound('unknownYear');
    const prev = yearData(y);
    Object.assign(y, (await request.json()) as S<'YearUpdateRequest'>);
    logYear('update', y, prev);
    return json(clone(y));
  }),
  http.delete(`${API}/years/:yearId`, async ({ params }) => {
    await latency();
    return toggle(params.yearId as string, true);
  }),
  http.post(`${API}/years/:yearId/restore`, async ({ params }) => {
    await latency();
    return toggle(params.yearId as string, false);
  }),
  http.get(`${API}/years/:yearId/history`, async ({ params }) => {
    await latency();
    return json(historyOf(params.yearId as string));
  }),

  http.post(`${API}/years/:yearId/autofill`, async ({ params, request }) => {
    await latency();
    const yearId = params.yearId as string;
    const q = new URL(request.url).searchParams;
    const source = q.get('sourceYearId') ?? '';
    if (!find(db.years, yearId) || !find(db.years, source)) return notFound('unknownYear');
    const only = q.getAll('teacherIds');
    // часы получают только преподаватели состава этого года; без teacherIds — все они
    if (only.some((id) => !isTeacherIn(yearId, id))) return notFound('teacherNotFound');
    const allowed = (id: string) => (only.length ? only.includes(id) : isTeacherIn(yearId, id));
    const from = new Map(alive(source).map((r) => [matchKey(r), r]));
    return apply('autofill', yearId, (r) => {
      const moved = from.get(matchKey(r))?.teachers.filter((t) => allowed(t.teacherId));
      if (!moved?.length) return null;
      const ids = new Set(moved.map((t) => t.teacherId));
      return [...r.teachers.filter((t) => !ids.has(t.teacherId)), ...clone(moved)];
    });
  }),
  http.post(`${API}/years/:yearId/autoremove`, async ({ params, request }) => {
    await latency();
    const yearId = params.yearId as string;
    if (!find(db.years, yearId)) return notFound('unknownYear');
    const ids = new URL(request.url).searchParams.getAll('teacherIds');
    return apply('autoremove', yearId, (r) => r.teachers.filter((t) => !ids.includes(t.teacherId)));
  }),

  http.get(`${API}/years/:yearId/diff`, async ({ params, request }) => {
    await latency();
    const cur = find(db.years, params.yearId as string);
    const target = find(db.years, new URL(request.url).searchParams.get('targetYearId') ?? '');
    if (!cur || !target) return notFound('unknownYear');
    const a = alive(cur.id);
    const b = alive(target.id);
    const keys = new Set([...a, ...b].map((r) => `${r.disciplineId}|${r.term}`));
    const rows = [...keys].map((key) => {
      const [disciplineId, term] = key.split('|');
      const match = (r: DbRecord) => r.disciplineId === disciplineId && r.term === Number(term);
      const x = a.filter(match);
      const y = b.filter(match);
      const left = diffSide(x);
      const right = diffSide(y);
      return {
        discipline: ref(db.disciplines, disciplineId),
        term: Number(term),
        status: !y.length ? 'added' : !x.length ? 'removed' : 'kept',
        currentHours: left.hours,
        currentTeachers: left.teachers,
        targetHours: right.hours,
        targetTeachers: right.teachers,
      };
    });
    return json({ currentYear: clone(cur), targetYear: clone(target), rows });
  }),
  http.get(`${API}/years/:yearId/diff/records`, async ({ params, request }) => {
    await latency();
    const q = new URL(request.url).searchParams;
    const cur = find(db.years, params.yearId as string);
    const target = find(db.years, q.get('targetYearId') ?? '');
    if (!cur || !target) return notFound('unknownYear');
    const disciplineId = q.get('disciplineId') ?? '';
    const of = (yearId: string) => alive(yearId).filter((r) => r.disciplineId === disciplineId).map(recordResponse);
    return json({
      currentYear: clone(cur),
      targetYear: clone(target),
      discipline: ref(db.disciplines, disciplineId),
      currentRecords: of(cur.id),
      targetRecords: of(target.id),
    });
  }),
];
