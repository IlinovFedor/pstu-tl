// Импорт, экспорт и отчёты. Данные года импорт не меняет — только список файлов и ленту операций.
import { http, HttpResponse } from 'msw';
import type { LogSetKind, S } from '@/api/types';
import { addLogSet, change, clone, db, find, isTeacher, nowIso, userRef, userResponse } from '../db';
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

const fileNotFound = () => notFound('codeFileNotFound');

/** Отчёты не привязаны к году в схеме — мок относит имеющиеся к текущему */
const reportYear = new Map(db.reports.map((r) => [r.id, SEED.year as string]));

function reportList(files: S<'FileReportResponse'>[]) {
  const ids = new Set(files.map((f) => f.teacherId));
  return { files: clone(files), teachers: db.users.filter((u) => ids.has(u.id)).map(userResponse) };
}

/** Удаление и восстановление файлов экспорта и отчётов */
function setDeleted<T extends { id: string; deletedAt: string | null }>(list: T[], id: string, deleted: boolean) {
  const f = find(list, id);
  if (!f) return fileNotFound();
  if (!!f.deletedAt === deleted) return apiError(400, 'codeBadRequest');
  f.deletedAt = deleted ? nowIso() : null;
  return deleted ? noContent() : json(clone(f));
}

/** Удаление и восстановление файла импорта отвечают операцией */
async function toggleImport(id: string, deleted: boolean) {
  await latency();
  const f = find(db.imports, id);
  if (!f) return fileNotFound();
  if (!!f.deletedAt === deleted) return apiError(400, 'codeBadRequest');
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
    if (!find(db.years, yearId)) return notFound('codeUnknownYear');
    const form = await request.formData();
    const file = form.get('file') as File;
    if (file.name.includes('error')) {
      const cells: S<'ImportCellError'>[] = [
        { term: 1, cell: 'F12', value: '18,5,0', code: 'ErrUnparsableHours' },
        { term: 1, cell: 'D27', value: 'ЭТФ АСУ -2x-1б', code: 'ErrUnparsableYearOfEnrollment' },
        { term: 1, cell: 'E31', value: '21++1', code: 'ErrUnparsableStudentsAmount' },
        { term: 2, cell: 'B8', value: 'Семинар', code: 'ErrUnexpectedRecordType' },
        { term: 2, cell: '44', value: '', code: 'ErrDuplicateRecordKey' },
      ];
      return apiError(400, 'codeInvalidFileData', 'invalid file data', { cells });
    }
    if (db.imports.some((f) => f.yearId === yearId && !f.deletedAt && f.name === file.name))
      return apiError(409, 'codeDuplicateFileData', 'duplicate file data');
    const created: ImportFile = {
      id: newId(),
      yearId,
      name: file.name,
      hash: newId().slice(-12),
      mode: form.get('mode') as S<'ImportMode'>,
      zeroForms: form.getAll('zeroForms') as S<'StudyForm'>[],
      deletedAt: null,
    };
    db.imports.push(created);
    const ls = logFile('import', created, null);
    return json({ file: clone(created), logSetId: ls.id }, 201);
  }),

  http.delete(`${API}/years/:yearId/import/:fileId`, ({ params }) => toggleImport(params.fileId as string, true)),
  http.post(`${API}/years/:yearId/import/:fileId/restore`, ({ params }) => toggleImport(params.fileId as string, false)),

  http.get(`${API}/years/:yearId/import/:fileId/history`, async ({ params }) => {
    await latency();
    const id = params.fileId as string;
    return json(
      db.logSets.flatMap(({ changes, ...logSet }) =>
        changes.filter((c) => c.entityType === 'fileImport' && c.entity.id === id).map((c) => ({ logSet, ...c })),
      ),
    );
  }),

  http.get(`${API}/years/:yearId/import/:fileId/download`, ({ params }) => {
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
  http.delete(`${API}/years/:yearId/export/:fileId`, ({ params }) => setDeleted(db.exports, params.fileId as string, true)),
  http.post(`${API}/years/:yearId/export/:fileId/restore`, ({ params }) =>
    setDeleted(db.exports, params.fileId as string, false),
  ),
  http.get(`${API}/years/:yearId/export/:fileId/download`, () => blob('export.xlsx')),

  http.get(`${API}/years/:yearId/reports`, async ({ params, request }) => {
    await latency();
    return json(reportList(live(db.reports.filter((r) => reportYear.get(r.id) === params.yearId), request.url)));
  }),
  http.post(`${API}/years/:yearId/reports`, async ({ params, request }) => {
    await latency();
    const yearId = params.yearId as string;
    const q = new URL(request.url).searchParams;
    const include = q.getAll('include');
    const exclude = q.getAll('exclude');
    const surname = (name: string) => name.split(' ')[0];
    const teachers = db.users.filter(
      (u) =>
        isTeacher(u) &&
        !u.deletedAt &&
        (!include.length || include.includes(surname(u.name))) &&
        !exclude.includes(surname(u.name)),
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
    return json(reportList(files), 201);
  }),
  http.get(`${API}/years/:yearId/reports/download-zip`, () => blob('reports.zip')),
  http.delete(`${API}/years/:yearId/reports/:fileId`, ({ params }) => setDeleted(db.reports, params.fileId as string, true)),
  http.post(`${API}/years/:yearId/reports/:fileId/restore`, ({ params }) =>
    setDeleted(db.reports, params.fileId as string, false),
  ),
  http.get(`${API}/years/:yearId/reports/:fileId/download`, () => blob('report.docx')),
];
