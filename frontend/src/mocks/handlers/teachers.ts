// Сводная ведомость ППС и записи преподавателя.
import { http } from 'msw';
import type { S } from '@/api/types';
import {
  calculations,
  db,
  find,
  recordResponse,
  staffRow,
  studyFormOfGroup,
  sumCalculations,
  tierOf,
  visibleRecords,
  yearTeacherResponse,
} from '../db';
import { API, json, latency, notFound } from '../http';

/** summaryIncomplete: план минус распределено по живым записям, где план больше */
function incomplete(yearId: string): S<'Calculations'> {
  const c = sumCalculations([]);
  for (const r of db.records) {
    if (r.yearId !== yearId || r.deletedAt) continue;
    const rest = r.hours - r.teachers.reduce((s, t) => s + t.hours, 0);
    if (rest <= 0) continue;
    const form = r.groups[0] ? studyFormOfGroup(r.groups[0]) : 'fullTime';
    c[`${form}HoursTerm${r.term === 1 ? 1 : 2}`] += rest;
  }
  const main = c.fullTimeHoursTerm1 + c.fullTimeHoursTerm2 + c.postgraduateHoursTerm1 + c.postgraduateHoursTerm2;
  c.calculatedWage = Math.round((main / find(db.years, yearId)!.wageNormalHours) * 100) / 100;
  return c;
}

export const handlers = [
  http.get(`${API}/years/:yearId/calculations`, async ({ params }) => {
    await latency();
    const yearId = params.yearId as string;
    if (!find(db.years, yearId)) return notFound('unknownYear');
    const withHours = new Set(
      db.records.filter((r) => r.yearId === yearId && !r.deletedAt).flatMap((r) => r.teachers.map((t) => t.teacherId)),
    );
    // преподаватели состава года: живые строка и пользователь, или есть часы в живых записях года
    const rows = db.yearTeachers
      .filter(
        (t) =>
          t.yearId === yearId &&
          t.job !== 'dispatcher' &&
          ((!t.deletedAt && !find(db.users, t.userId)?.deletedAt) || withHours.has(t.userId)),
      )
      .map((t) => ({ ...yearTeacherResponse(t), ...calculations(yearId, t.userId) }));
    const tier = (n: 1 | 2 | 3) => sumCalculations(rows.filter((r) => tierOf(r.job) === n));
    return json({
      summaryTier1: tier(1),
      summaryTier2: tier(2),
      summaryTier3: tier(3),
      summaryOverall: sumCalculations(rows),
      summaryIncomplete: incomplete(yearId),
      summaryTeachers: rows,
    });
  }),

  http.get(`${API}/years/:yearId/calculations/:userId`, async ({ params }) => {
    await latency();
    const yearId = params.yearId as string;
    if (!find(db.years, yearId)) return notFound('unknownYear');
    const row = staffRow(yearId, params.userId as string);
    if (!row || row.job === 'dispatcher') return notFound('teacherNotFound');
    const records = visibleRecords(yearId, (r) => r.teachers.some((t) => t.teacherId === row.userId)).map(recordResponse);
    return json({ teacher: yearTeacherResponse(row), calculations: calculations(yearId, row.userId), records });
  }),
];
