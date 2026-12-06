// Лента операций и откат. Мок меняет только записи, составы годов и файлы импорта: остальному достаточно новой операции.
import { http } from 'msw';
import type { LogChange, LogSet, S } from '@/api/types';
import { addLogSet, change, clone, db, find, hasHoursIn, nowIso } from '../db';
import { API, apiError, json, latency, notFound } from '../http';

/** Состояние после отката: `prev`, а у созданной операцией сущности — удалённое текущее */
function reverted(c: LogChange): LogChange {
  const next = c.prev ?? { ...c.new, deletedAt: nowIso() };
  if (c.entityType === 'record') {
    const r = find(db.records, c.entity.id);
    if (r) Object.assign(r, clone(next));
  }
  if (c.entityType === 'yearTeacher') {
    const row = find(db.yearTeachers, c.entity.id);
    if (row) Object.assign(row, clone(next));
  }
  return change(c.entityType, c.entity, c.new, next);
}

/** Откат `import` и `fileRestore` удаляет файл, откат `fileDelete` восстанавливает */
function revertFile(ls: LogSet) {
  const c = ls.changes.find((x) => x.entityType === 'fileImport');
  const file = c && find(db.imports, c.entity.id);
  if (!file) return apiError(400, 'badRequest', 'no file in log set');
  const remove = ls.kind !== 'fileDelete';
  if (!!file.deletedAt === remove) return apiError(400, 'badRequest', 'file is already in this state');
  const { id, yearId, ...data } = file;
  const prev: S<'FileImportData'> = clone(data);
  file.deletedAt = remove ? nowIso() : null;
  const next: S<'FileImportData'> = { ...prev, deletedAt: file.deletedAt };
  return json(addLogSet(remove ? 'fileDelete' : 'fileRestore', yearId, [change('fileImport', { id, name: file.name }, prev, next)], ls.id));
}

export const handlers = [
  http.get(`${API}/log-sets`, async ({ request }) => {
    await latency();
    const yearId = new URL(request.url).searchParams.get('yearId');
    return json(
      db.logSets
        .filter((ls) => ls.yearId === yearId)
        .sort((a, b) => b.id.localeCompare(a.id))
        .map(({ changes, ...summary }) => ({ ...summary, changesCount: changes.length })),
    );
  }),

  http.get(`${API}/log-sets/:logSetId`, async ({ params }) => {
    await latency();
    const ls = find(db.logSets, params.logSetId as string);
    return ls ? json(clone(ls)) : notFound('unknownLogSet');
  }),

  http.post(`${API}/log-sets/:logSetId/revert`, async ({ params }) => {
    await latency();
    const ls = find(db.logSets, params.logSetId as string);
    if (!ls) return notFound('unknownLogSet');
    if (ls.kind === 'import' || ls.kind === 'fileDelete' || ls.kind === 'fileRestore') return revertFile(ls);
    // чтобы был виден отказ: нельзя удалить созданную операцией группу, по которой есть записи
    const busy = ls.changes.some(
      (c) => c.entityType === 'group' && !c.prev && db.records.some((r) => !r.deletedAt && r.groups.includes(c.entity.id)),
    );
    if (busy) return apiError(409, 'cannotRevert', 'group is used by records');
    // откат не делает диспетчером человека с часами в году
    const toDispatcher = ls.changes.some((c) => {
      if (c.entityType !== 'yearTeacher' || !c.prev || c.prev.job !== 'dispatcher' || c.new.job === 'dispatcher') return false;
      return hasHoursIn(c.new.yearId, c.new.userId);
    });
    if (toDispatcher) return apiError(409, 'teacherHasHours', 'person has hours in the year records');
    return json(addLogSet('revert', ls.yearId, ls.changes.map(reverted), ls.id));
  }),
];
