import { http } from 'msw';
import type { PlanHours } from '@/api/types';
import { clone, db, find, recordResponse, userRef, visibleRecords } from '../db';
import { API, json, latency, notFound } from '../http';

export const handlers = [
  http.get(`${API}/years/:yearId/disciplines`, async ({ params }) => {
    await latency();
    const yearId = params.yearId as string;
    if (!find(db.years, yearId)) return notFound('codeUnknownYear');
    const ids = new Set(visibleRecords(yearId, () => true).map((r) => r.disciplineId));
    const out = db.disciplines
      .filter((d) => ids.has(d.id))
      .map((d) => {
        const recs = visibleRecords(yearId, (r) => r.disciplineId === d.id).map(recordResponse);
        const live = recs.filter((r) => !r.deletedAt);
        const teachers = new Map<string, string>();
        for (const r of live) for (const t of r.teachers) teachers.set(t.teacherId, userRef(t.teacherId).name);
        return {
          ...clone(d),
          planHoursTotal: live.reduce((s, r) => s + r.hours, 0),
          distributedHoursTotal: live.reduce((s, r) => s + r.distributedHours, 0),
          isComplete: live.every((r) => r.isComplete),
          hasErrors: recs.some((r) => r.issues.length > 0),
          teachers: [...teachers].map(([id, name]) => ({ id, name })),
        };
      })
      .sort((a, b) => a.name.localeCompare(b.name, 'ru'));
    return json(out);
  }),

  http.get(`${API}/years/:yearId/disciplines/:disciplineId`, async ({ params }) => {
    await latency();
    const yearId = params.yearId as string;
    const d = find(db.disciplines, params.disciplineId as string);
    if (!find(db.years, yearId)) return notFound('codeUnknownYear');
    if (!d) return notFound('codeUnknownDiscipline');
    const records = visibleRecords(yearId, (r) => r.disciplineId === d.id).map(recordResponse);
    const planHours: PlanHours = {};
    const distributedHours: PlanHours = {};
    for (const r of records) {
      if (r.deletedAt) continue;
      planHours[r.recordType] = (planHours[r.recordType] ?? 0) + r.hours;
      distributedHours[r.recordType] = (distributedHours[r.recordType] ?? 0) + r.distributedHours;
    }
    return json({ discipline: clone(d), planHours, distributedHours, records });
  }),
];
