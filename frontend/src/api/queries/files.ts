// Экран «Файлы»: импорт РНК, экспорт, отчёты.
// Ключи начинаются с ['years', yearId], поэтому их обновляет invalidateYear.
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../client';
import type { S } from '../types';
import { invalidateYear } from './keys';

export type ImportFileResponse = S<'FileImportResponse'>;
export type ExportFileResponse = S<'FileExportResponse'>;
export type ReportFileResponse = S<'FileReportResponse'>;
export type ImportMode = S<'ImportMode'>;
export type ImportCellError = S<'ImportCellError'>;

const filesKey = (yearId: string) => ['years', yearId, 'files'] as const;
const historyKey = (yearId: string, fileId: string) => [...filesKey(yearId), 'import', fileId, 'history'] as const;

// ---------- импорт ----------

export function useImportedFiles(yearId: string, showDeleted: boolean) {
  return useQuery({
    queryKey: [...filesKey(yearId), 'import', { showDeleted }],
    queryFn: () =>
      unwrap(api.GET('/years/{yearId}/import', { params: { path: { yearId }, query: { showDeleted } } })),
  });
}

const historyQuery = (yearId: string, fileId: string) => ({
  queryKey: historyKey(yearId, fileId),
  queryFn: () =>
    unwrap(api.GET('/years/{yearId}/import/{fileId}/history', { params: { path: { yearId, fileId } } })),
});

export function useImportHistory(yearId: string, fileId: string | null) {
  return useQuery({ ...historyQuery(yearId, fileId ?? ''), enabled: !!fileId });
}

/** Автор загрузки по файлам: в FileImportResponse его нет, берётся из первой операции истории */
export function useImportAuthors(yearId: string, fileIds: string[]): Map<string, string> {
  const results = useQueries({ queries: fileIds.map((id) => historyQuery(yearId, id)) });
  return new Map(
    results.flatMap((r, i) => {
      const author = r.data?.[0]?.logSet.author.name;
      return author ? [[fileIds[i], author] as const] : [];
    }),
  );
}

export function useImportFile(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ file, mode, zeroForms }: { file: File; mode: ImportMode; zeroForms: S<'StudyForm'>[] }) =>
      unwrap(
        api.POST('/years/{yearId}/import', {
          params: { path: { yearId } },
          // в схеме двоичное поле описано как string
          body: { file: file as unknown as string, mode, zeroForms },
          bodySerializer: () => {
            const form = new FormData();
            form.append('file', file, file.name);
            form.append('mode', mode);
            for (const f of zeroForms) form.append('zeroForms', f);
            return form;
          },
        }),
      ),
    // импорт создаёт и справочники с группами (отдельная операция без года)
    onSuccess: () =>
      Promise.all([
        invalidateYear(qc, yearId),
        qc.invalidateQueries({ queryKey: ['catalog'] }),
        qc.invalidateQueries({ queryKey: ['log-sets', 'catalog'] }),
      ]),
  });
}

export function useToggleImportedFile(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, deletedAt }: ImportFileResponse) => {
      const params = { path: { yearId, fileId: id } };
      return deletedAt
        ? unwrap(api.POST('/years/{yearId}/import/{fileId}/restore', { params }))
        : unwrap(api.DELETE('/years/{yearId}/import/{fileId}', { params }));
    },
    onSuccess: () => invalidateYear(qc, yearId),
  });
}

// ---------- экспорт ----------

export function useExportedFiles(yearId: string, showDeleted: boolean) {
  return useQuery({
    queryKey: [...filesKey(yearId), 'export', { showDeleted }],
    queryFn: () =>
      unwrap(api.GET('/years/{yearId}/export', { params: { path: { yearId }, query: { showDeleted } } })),
  });
}

export function useCreateExport(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => unwrap(api.POST('/years/{yearId}/export', { params: { path: { yearId } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: [...filesKey(yearId), 'export'] }),
  });
}

export function useToggleExportedFile(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, deletedAt }: ExportFileResponse) => {
      const params = { path: { yearId, fileId: id } };
      if (deletedAt) await unwrap(api.POST('/years/{yearId}/export/{fileId}/restore', { params }));
      else await unwrap(api.DELETE('/years/{yearId}/export/{fileId}', { params }));
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: [...filesKey(yearId), 'export'] }),
  });
}

// ---------- отчёты ----------

export function useReports(yearId: string, showDeleted: boolean) {
  return useQuery({
    queryKey: [...filesKey(yearId), 'reports', { showDeleted }],
    queryFn: () =>
      unwrap(api.GET('/years/{yearId}/reports', { params: { path: { yearId }, query: { showDeleted } } })),
  });
}

export type ReportOptions = { include: string[]; exclude: string[]; isProject: boolean; overwrite: boolean };

export function useCreateReports(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ include, exclude, isProject, overwrite }: ReportOptions) =>
      unwrap(
        api.POST('/years/{yearId}/reports', {
          params: {
            path: { yearId },
            query: {
              include: include.length ? include : undefined,
              exclude: exclude.length ? exclude : undefined,
              isProject,
              overwrite,
            },
          },
        }),
      ),
    onSuccess: () => qc.invalidateQueries({ queryKey: [...filesKey(yearId), 'reports'] }),
  });
}

export function useToggleReport(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, deletedAt }: ReportFileResponse) => {
      const params = { path: { yearId, fileId: id } };
      if (deletedAt) await unwrap(api.POST('/years/{yearId}/reports/{fileId}/restore', { params }));
      else await unwrap(api.DELETE('/years/{yearId}/reports/{fileId}', { params }));
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: [...filesKey(yearId), 'reports'] }),
  });
}

// ---------- скачивание ----------

export type Download =
  | { kind: 'import' | 'export' | 'report'; fileId: string; name: string }
  | { kind: 'zip'; date: string; name: string };

/** Имя из Content-Disposition, если сервер его прислал */
function dispositionName(response: Response): string | null {
  const header = response.headers.get('content-disposition') ?? '';
  const encoded = /filename\*=UTF-8''([^;]+)/i.exec(header)?.[1];
  if (encoded) return decodeURIComponent(encoded);
  return /filename="?([^";]+)"?/i.exec(header)?.[1] ?? null;
}

/** Скачивает через API-клиент (а не ссылкой), чтобы ошибка сервера была видна пользователю */
export function useDownload(yearId: string) {
  return useMutation({
    mutationFn: async (d: Download) => {
      const request = () => {
        const parseAs = 'blob' as const;
        if (d.kind === 'zip')
          return api.GET('/years/{yearId}/reports/download-zip', {
            params: { path: { yearId }, query: { date: d.date } },
            parseAs,
          });
        const params = { path: { yearId, fileId: d.fileId } };
        if (d.kind === 'import') return api.GET('/years/{yearId}/import/{fileId}/download', { params, parseAs });
        if (d.kind === 'export') return api.GET('/years/{yearId}/export/{fileId}/download', { params, parseAs });
        return api.GET('/years/{yearId}/reports/{fileId}/download', { params, parseAs });
      };
      const res = await request();
      const blob = await unwrap<unknown>(Promise.resolve(res));
      const url = URL.createObjectURL(blob as Blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = dispositionName(res.response) ?? d.name;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    },
  });
}
