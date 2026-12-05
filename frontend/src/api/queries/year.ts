// Экраны «Год», «Годы» и «Сравнение»: CRUD годов, автозаполнение, автоудаление, diff.
import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../client';
import type { LogSet, S, YearResponse } from '../types';
import { invalidateYear } from './keys';

export type YearParams = S<'YearParams'>;
export type YearRequest = S<'YearRequest'>;

/** Правки года пишутся в ленту года, создание - в ленту справочников; имена и параметры лет видны везде */
const invalidateYears = (qc: QueryClient) =>
  Promise.all([qc.invalidateQueries({ queryKey: ['years'] }), qc.invalidateQueries({ queryKey: ['log-sets'] })]);

/** Кладёт ответ сервера во все списки лет, не дожидаясь перезагрузки */
function patchYear(qc: QueryClient, year: YearResponse) {
  qc.setQueriesData<YearResponse[]>({ queryKey: ['years', 'list'] }, (list) =>
    list?.map((y) => (y.id === year.id ? year : y)),
  );
}

export function useCreateYear() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: YearRequest) => unwrap(api.POST('/years', { body })),
    onSuccess: () => invalidateYears(qc),
  });
}

/**
 * Правка параметра года. Год отправляется целиком, поэтому сохранения идут по очереди (scope),
 * и каждое собирает тело из последнего ответа сервера — соседняя правка не затирается.
 */
export function useUpdateYear(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    scope: { id: `year-${yearId}` },
    mutationFn: async (patch: Partial<YearParams>) => {
      const cur = qc
        .getQueryData<YearResponse[]>(['years', 'list', { showDeleted: true }])
        ?.find((y) => y.id === yearId);
      if (!cur) throw new Error('год не загружен');
      const { wageNormalHours, extHourlyWageTier1, extHourlyWageTier2, extHourlyWageTier3, wageTolerance } = cur;
      const res = await unwrap(
        api.PUT('/years/{yearId}', {
          params: { path: { yearId } },
          body: { wageNormalHours, extHourlyWageTier1, extHourlyWageTier2, extHourlyWageTier3, wageTolerance, ...patch },
        }),
      );
      patchYear(qc, res);
      return res;
    },
    onSuccess: () => invalidateYears(qc),
  });
}

export function useToggleYear() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, deletedAt }: YearResponse) => {
      const params = { path: { yearId: id } };
      if (deletedAt) await unwrap(api.POST('/years/{yearId}/restore', { params }));
      else await unwrap(api.DELETE('/years/{yearId}', { params }));
    },
    onSuccess: () => invalidateYears(qc),
  });
}

export function useYearHistory(yearId: string | null) {
  return useQuery({
    queryKey: ['years', yearId ?? '', 'history'],
    queryFn: () => unwrap(api.GET('/years/{yearId}/history', { params: { path: { yearId: yearId! } } })),
    enabled: !!yearId,
  });
}

/** `undefined` в ответе — 204: менять нечего, операция не создана */
export function useAutofill(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ sourceYearId, teacherIds }: { sourceYearId: string; teacherIds?: string[] }) =>
      unwrap<LogSet | undefined>(
        api.POST('/years/{yearId}/autofill', { params: { path: { yearId }, query: { sourceYearId, teacherIds } } }),
      ),
    onSuccess: () => invalidateYear(qc, yearId),
  });
}

export function useAutoremove(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (teacherIds: string[]) =>
      unwrap<LogSet | undefined>(
        api.POST('/years/{yearId}/autoremove', { params: { path: { yearId }, query: { teacherIds } } }),
      ),
    onSuccess: () => invalidateYear(qc, yearId),
  });
}

// ---------- сравнение ----------

export function useDiffs(yearId: string, targetYearId: string | null) {
  return useQuery({
    queryKey: ['years', yearId, 'diff', targetYearId],
    queryFn: () =>
      unwrap(api.GET('/years/{yearId}/diff', { params: { path: { yearId }, query: { targetYearId: targetYearId! } } })),
    enabled: !!targetYearId,
    // правки целевого года ключ текущего не инвалидируют
    staleTime: 0,
  });
}

export function useDiffRecords(yearId: string, targetYearId: string, disciplineId: string | null) {
  return useQuery({
    queryKey: ['years', yearId, 'diff', targetYearId, disciplineId],
    queryFn: () =>
      unwrap(
        api.GET('/years/{yearId}/diff/records', {
          params: { path: { yearId }, query: { targetYearId, disciplineId: disciplineId! } },
        }),
      ),
    enabled: !!disciplineId,
    staleTime: 0,
  });
}
