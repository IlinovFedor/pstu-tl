// Импорт, экспорт и отчёты. Данные года импорт не меняет — только список файлов и ленту операций.
import { http, HttpResponse } from 'msw';
import type { LogSetKind, S } from '@/api/types';
import { addLogSet, change, clone, db, find, nowIso, userRef, yearTeacherResponse } from '../db';
import { newId, SEED, uuid7 } from '../ids';
import { API, apiError, boolParam, json, latency, noContent, notFound } from '../http';

type ImportFile = S<'FileImportResponse'>;

const importData = ({ id: _id, yearId: _yearId, ...data }: ImportFile): S<'FileImportData'> => clone(data);

// в сиде операция импорта есть только у первого файла: остальным добавляем, чтобы были автор и история
for (const [i, f] of db.imports.entries()) {
  if (db.logSets.some((ls) => ls.changes.some((c) => c.entity.id === f.id))) continue;
  db.logSets.push({
    id: uuid7(Date.UTC(2026, 10, 1 + i, 8, 15), 900 + i),
    author: userRef(SEED.dispatcher),
    kind: 'import',
    yearId: f.yearId,
    revertsLogSetId: null,
    changes: [change('fileImport', { id: f.id, name: f.name }, null, { ...importData(f), deletedAt: null })],
  });
}

function logFile(kind: LogSetKind, f: ImportFile, prev: S<'FileImportData'> | null) {
  return addLogSet(kind, f.yearId, [change('fileImport', { id: f.id, name: f.name }, prev, importData(f))]);
}

const live = <T extends { deletedAt: string | null }>(list: T[], url: string) =>
  boolParam(new URL(url), 'showDeleted') ? list : list.filter((x) => !x.deletedAt);

const blob = (name: string) =>
  new HttpResponse(new Blob([`Мок-файл: ${name}`]), {
    headers: {
      'Content-Type': 'application/octet-stream',
      'Content-Disposition': `attachment; filename*=UTF-8''${encodeURIComponent(name)}`,
    },
  });

const fileNotFound = () => notFound('fileNotFound');

/** Отчёты не привязаны к году в схеме — мок относит имеющиеся к текущему */
const reportYear = new Map(db.reports.map((r) => [r.id, SEED.year as string]));

/** Файлы и преподаватели состава года (строки, в том числе удалённые: по ним подписаны файлы) */
function reportList(yearId: string, files: S<'FileReportResponse'>[]) {
  const teachers = db.yearTeachers.filter((t) => t.yearId === yearId && t.job !== 'dispatcher').map(yearTeacherResponse);
  return { files: clone(files), teachers };
}

/** Удаление и восстановление файлов экспорта и отчётов */
function setDeleted<T extends { id: string; deletedAt: string | null }>(list: T[], id: string, deleted: boolean) {
  const f = find(list, id);
  if (!f) return fileNotFound();
  if (!!f.deletedAt === deleted) return apiError(400, 'badRequest');
  f.deletedAt = deleted ? nowIso() : null;
  return deleted ? noContent() : json(clone(f));
}

/** Удаление и восстановление файла импорта отвечают операцией */
async function toggleImport(id: string, deleted: boolean) {
  await latency();
  const f = find(db.imports, id);
  if (!f) return fileNotFound();
  if (!!f.deletedAt === deleted) return apiError(400, 'badRequest');
  if (!deleted && db.imports.some((x) => x.yearId === f.yearId && !x.deletedAt))
    return apiError(409, 'liveFileExists', 'year already has a live file');
  const prev = importData(f);
  f.deletedAt = deleted ? nowIso() : null;
  return json(logFile(deleted ? 'fileDelete' : 'fileRestore', f, prev));
}

export const handlers = [
  http.get(`${API}/years/:yearId/import`, async ({ params, request }) => {
    await latency();
    return json(live(db.imports.filter((f) => f.yearId === params.yearId), request.url));
  }),

  http.post(`${API}/years/:yearId/import`, async ({ params, request }) => {
    await latency();
    const yearId = params.yearId as string;
    if (!find(db.years, yearId)) return notFound('unknownYear');
    const form = await request.formData();
    const file = form.get('file') as File;
    if (file.name.includes('error')) {
      const cells: S<'ImportCellError'>[] = [
        { sheet: 'Осенний семестр', cell: 'M12', value: '18,5,0', code: 'unparsableNumber' },
        { sheet: 'Осенний семестр', cell: 'F27', value: 'ЭТФ АСУ -2x-1б', code: 'unparsableGroupCell' },
        { sheet: 'Весенний семестр', cell: 'H8', value: 'Семинар', code: 'unexpectedRecordType' },
        { sheet: 'Весенний семестр', cell: 'AB3', value: 'Проф. Иванов И. И.', code: 'conflictingJob' },
      ];
      return apiError(400, 'invalidFileData', 'invalid file data', { cells });
    }
    // мок: «тот же план» = то же имя файла
    const live = db.imports.find((f) => f.yearId === yearId && !f.deletedAt);
    if (live && live.name === file.name) return apiError(409, 'duplicateFileData', 'duplicate file data');
    if (live) return apiError(409, 'liveFileExists', 'year already has a live file');
    const created: ImportFile = {
      id: newId(),
      yearId,
      name: file.name,
      hash: newId().slice(-12),
      teacherHours: form.get('teacherHours') === 'true',
      deletedAt: null,
    };
    db.imports.push(created);
    const ls = logFile('import', created, null);
    return json({ file: clone(created), logSetId: ls.id }, 201);
  }),

  http.delete(`${API}/import/:fileId`, ({ params }) => toggleImport(params.fileId as string, true)),
  http.post(`${API}/import/:fileId/restore`, ({ params }) => toggleImport(params.fileId as string, false)),

  http.get(`${API}/import/:fileId/history`, async ({ params }) => {
    await latency();
    const id = params.fileId as string;
    return json(
      db.logSets.flatMap(({ changes, ...logSet }) =>
        changes.filter((c) => c.entityType === 'fileImport' && c.entity.id === id).map((c) => ({ logSet, ...c })),
      ),
    );
  }),

  http.get(`${API}/import/:fileId/download`, ({ params }) => {
    const f = find(db.imports, params.fileId as string);
    return f ? blob(f.name) : fileNotFound();
  }),

  http.get(`${API}/years/:yearId/export`, async ({ params, request }) => {
    await latency();
    return json(live(db.exports.filter((f) => f.yearId === params.yearId), request.url));
  }),
  http.post(`${API}/years/:yearId/export`, async ({ params }) => {
    await latency();
    const created = { id: newId(), yearId: params.yearId as string, deletedAt: null };
    db.exports.push(created);
    return json(created, 201);
  }),
  http.delete(`${API}/export/:fileId`, ({ params }) => setDeleted(db.exports, params.fileId as string, true)),
  http.post(`${API}/export/:fileId/restore`, ({ params }) =>
    setDeleted(db.exports, params.fileId as string, false),
  ),
  http.get(`${API}/export/:fileId/download`, () => blob('export.xlsx')),

  http.get(`${API}/years/:yearId/reports`, async ({ params, request }) => {
    await latency();
    const yearId = params.yearId as string;
    return json(reportList(yearId, live(db.reports.filter((r) => reportYear.get(r.id) === yearId), request.url)));
  }),
  http.post(`${API}/years/:yearId/reports`, async ({ params, request }) => {
    await latency();
    const yearId = params.yearId as string;
    const q = new URL(request.url).searchParams;
    const include = q.getAll('include');
    const exclude = q.getAll('exclude');
    const surname = (name: string) => name.split(' ')[0];
    // живые преподаватели состава года
    const teachers = db.yearTeachers
      .filter((t) => t.yearId === yearId && t.job !== 'dispatcher' && !t.deletedAt)
      .map((t) => find(db.users, t.userId)!)
      .filter(
        (u) =>
          !u.deletedAt && (!include.length || include.includes(surname(u.name))) && !exclude.includes(surname(u.name)),
      );
    const files: S<'FileReportResponse'>[] = [];
    for (const t of teachers) {
      const old = db.reports.find((r) => r.teacherId === t.id && !r.deletedAt && reportYear.get(r.id) === yearId);
      if (old && q.get('overwrite') !== 'true') continue;
      if (old) db.reports.splice(db.reports.indexOf(old), 1);
      const created = { id: newId(), teacherId: t.id, deletedAt: null };
      db.reports.push(created);
      reportYear.set(created.id, yearId);
      files.push(created);
    }
    return json(reportList(yearId, files), 201);
  }),
  http.get(`${API}/years/:yearId/reports/download-zip`, () => blob('reports.zip')),
  http.delete(`${API}/reports/:fileId`, ({ params }) => setDeleted(db.reports, params.fileId as string, true)),
  http.post(`${API}/reports/:fileId/restore`, ({ params }) =>
    setDeleted(db.reports, params.fileId as string, false),
  ),
  http.get(`${API}/reports/:fileId/download`, () => blob('report.docx')),
];
