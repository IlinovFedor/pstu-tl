// Сводная ведомость ППС и записи преподавателя.
import { http } from 'msw';
import type { S } from '@/api/types';
import {
  calculations,
  db,
  find,
  isTeacher,
  recordResponse,
  studyFormOfGroup,
  sumCalculations,
  tierOf,
  userResponse,
  visibleRecords,
} from '../db';
import { API, json, latency, notFound } from '../http';

/** summaryIncomplete: план минус распределено по живым записям, где план больше */
function incomplete(yearId: string): S<'Calculations'> {
  const c = sumCalculations([]);
  for (const r of db.records) {
    if (r.yearId !== yearId || r.deletedAt) continue;
    const rest = r.hours - r.teachers.reduce((s, t) => s + t.hours, 0);
    if (rest <= 0) continue;
    const form = r.groups[0] ? studyFormOfGroup(r.groups[0].groupId) : 'fullTime';
    c[`${form}HoursTerm${r.term === 1 ? 1 : 2}`] += rest;
  }
  const main = c.fullTimeHoursTerm1 + c.fullTimeHoursTerm2 + c.postgraduateHoursTerm1 + c.postgraduateHoursTerm2;
  c.calculatedWage = Math.round((main / find(db.years, yearId)!.wageNormalHours) * 100) / 100;
  return c;
}

export const handlers = [
  http.get(`${API}/years/:yearId/teachers`, async ({ params }) => {
    await latency();
    const yearId = params.yearId as string;
    if (!find(db.years, yearId)) return notFound('codeUnknownYear');
    const withHours = new Set(
      db.records.filter((r) => r.yearId === yearId && !r.deletedAt).flatMap((r) => r.teachers.map((t) => t.teacherId)),
    );
    const rows = db.users
      .filter((u) => isTeacher(u) && (!u.deletedAt || withHours.has(u.id)))
      .map((u) => ({ ...userResponse(u), ...calculations(yearId, u.id) }));
    const tier = (n: 1 | 2 | 3) => sumCalculations(rows.filter((r) => tierOf(r.role) === n));
    return json({
      summaryTier1: tier(1),
      summaryTier2: tier(2),
      summaryTier3: tier(3),
      summaryOverall: sumCalculations(rows),
      summaryIncomplete: incomplete(yearId),
      summaryTeachers: rows,
    });
  }),

  http.get(`${API}/years/:yearId/teachers/:teacherId`, async ({ params }) => {
    await latency();
    const yearId = params.yearId as string;
    const u = find(db.users, params.teacherId as string);
    if (!find(db.years, yearId)) return notFound('codeUnknownYear');
    if (!u || !isTeacher(u)) return notFound('codeTeacherNotFound');
    const records = visibleRecords(yearId, (r) => r.teachers.some((t) => t.teacherId === u.id)).map(recordResponse);
    return json({ teacher: userResponse(u), calculations: calculations(yearId, u.id), records });
  }),
];
