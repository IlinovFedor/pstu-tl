// Лента операций и откат. Мок меняет только записи и файлы импорта: остальному достаточно новой операции.
import { http } from 'msw';
import type { LogChange, LogSet, S } from '@/api/types';
import { addLogSet, change, clone, db, find, nowIso } from '../db';
import { API, apiError, json, latency, notFound } from '../http';

/** Состояние после отката: `prev`, а у созданной операцией сущности — удалённое текущее */
function reverted(c: LogChange): LogChange {
  const next = c.prev ?? { ...c.new, deletedAt: nowIso() };
  if (c.entityType === 'record') {
    const r = find(db.records, c.entity.id);
    if (r) Object.assign(r, clone(next));
  }
  return change(c.entityType, c.entity, c.new, next);
}

/** Откат `import` и `fileRestore` удаляет файл, откат `fileDelete` восстанавливает */
function revertFile(ls: LogSet) {
  const c = ls.changes.find((x) => x.entityType === 'fileImport');
  const file = c && find(db.imports, c.entity.id);
  if (!file) return apiError(400, 'codeBadRequest', 'no file in log set');
  const remove = ls.kind !== 'fileDelete';
  if (!!file.deletedAt === remove) return apiError(400, 'codeBadRequest', 'file is already in this state');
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
    return ls ? json(clone(ls)) : notFound('codeUnknownLogSet');
  }),

  http.post(`${API}/log-sets/:logSetId/revert`, async ({ params }) => {
    await latency();
    const ls = find(db.logSets, params.logSetId as string);
    if (!ls) return notFound('codeUnknownLogSet');
    if (ls.kind === 'import' || ls.kind === 'fileDelete' || ls.kind === 'fileRestore') return revertFile(ls);
    // чтобы был виден отказ: нельзя удалить созданную операцией группу, по которой есть записи
    const busy = ls.changes.some(
      (c) => c.entityType === 'group' && !c.prev && db.records.some((r) => !r.deletedAt && r.groups.some((g) => g.groupId === c.entity.id)),
    );
    if (busy) return apiError(409, 'codeCannotRevert', 'group is used by records');
    return json(addLogSet('revert', ls.yearId, ls.changes.map(reverted), ls.id));
  }),
];
