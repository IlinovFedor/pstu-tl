// Состав года: люди года с должностью и ставкой, их правка, удаление, восстановление и история.
// Преподаватели для комбобоксов всех экранов года берутся отсюда. Ключи начинаются с ['years', yearId],
// поэтому после правки их обновляет invalidateYear вместе с ведомостью и записями.
import { useMemo } from 'react';
import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { isTeacherJob, jobLabel } from '@/lib/labels';
import type { ComboItem } from '@/ui/EntityCombo';
import { api, unwrap } from '../client';
import { isApiError } from '../errors';
import type { S, YearTeacher } from '../types';
import { invalidateYear, keys } from './keys';

export type YearTeacherRequest = S<'YearTeacherRequest'>;
export type YearTeacherCreateRequest = S<'YearTeacherCreateRequest'>;

const byUser = (yearId: string, userId: string) => ({ path: { yearId, userId } });

/** Удалён сам пользователь или его строка в составе года */
export const isGone = (t: YearTeacher) => !!t.deletedAt || !!t.user.deletedAt;

/**
 * Весь состав года, включая удалённых из него: экран состава фильтрует сам, комбобоксы показывают удалённых
 * помеченными (назначение на них остаётся в записях).
 */
export function useYearStaff(yearId: string) {
  return useQuery({
    queryKey: keys.yearStaff(yearId, true),
    queryFn: () => unwrap(api.GET('/years/{yearId}/users', { params: { path: { yearId }, query: { showDeleted: true } } })),
    staleTime: 60_000,
  });
}

/** Преподаватели состава года (не диспетчеры) для комбобоксов: id — id пользователя, как `teacherId` назначений */
export function useYearTeacherItems(yearId: string) {
  const staff = useYearStaff(yearId);
  const items = useMemo<ComboItem[]>(
    () =>
      (staff.data ?? [])
        .filter((t) => isTeacherJob(t.job))
        .sort((a, b) => Number(isGone(a)) - Number(isGone(b)) || a.user.name.localeCompare(b.user.name, 'ru'))
        .map((t) => ({
          id: t.userId,
          name: t.user.name,
          deleted: isGone(t),
          description: jobLabel[t.job],
        })),
    [staff.data],
  );
  return { items, isLoading: staff.isLoading, error: staff.error, refetch: staff.refetch };
}

/** Ставка есть ровно у преподавателей (описание YearTeacherRequest): у диспетчера null, у преподавателя без ставки — 1 */
export function normalizeYearTeacher(r: YearTeacherRequest): YearTeacherRequest {
  if (!isTeacherJob(r.job)) return { job: r.job, wage: null };
  return { job: r.job, wage: r.wage ?? 1 };
}

function putRow(qc: QueryClient, yearId: string, row: YearTeacher) {
  qc.setQueryData<YearTeacher[]>(keys.yearStaff(yearId, true), (list) =>
    list && (list.some((x) => x.userId === row.userId) ? list.map((x) => (x.userId === row.userId ? row : x)) : [...list, row]),
  );
}

export function useCreateYearTeacher(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: YearTeacherCreateRequest) =>
      unwrap(api.POST('/years/{yearId}/users', { params: { path: { yearId } }, body })),
    onSuccess: (row) => {
      putRow(qc, yearId, row);
      return invalidateYear(qc, yearId);
    },
    // строка уже есть: список устарел, обновляем его, чтобы форма предложила восстановить или открыть её
    onError: (e) => isApiError(e, 'alreadyInYear') && qc.invalidateQueries({ queryKey: keys.yearStaff(yearId, true) }),
  });
}

/**
 * Правка должности и ставки. Строка отправляется целиком, поэтому сохранения идут по очереди (scope),
 * а тело собирается из последнего ответа сервера: соседняя правка не затирается.
 */
export function useUpdateYearTeacher(yearId: string, userId: string) {
  const qc = useQueryClient();
  return useMutation({
    scope: { id: `year-teacher-${yearId}-${userId}` },
    mutationFn: async (patch: Partial<YearTeacherRequest>) => {
      const current = qc.getQueryData<YearTeacher[]>(keys.yearStaff(yearId, true))?.find((x) => x.userId === userId);
      if (!current) throw new Error('строка состава не загружена');
      const body = normalizeYearTeacher({ job: current.job, wage: current.wage, ...patch });
      const row = await unwrap(api.PUT('/years/{yearId}/users/{userId}', { params: byUser(yearId, userId), body }));
      putRow(qc, yearId, row);
      return row;
    },
    onSuccess: () => invalidateYear(qc, yearId),
  });
}

/** Удалить из состава или восстановить в нём */
export function useToggleYearTeacher(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ userId, deletedAt }: Pick<YearTeacher, 'userId' | 'deletedAt'>) => {
      if (deletedAt) return unwrap(api.POST('/years/{yearId}/users/{userId}/restore', { params: byUser(yearId, userId) }));
      await unwrap(api.DELETE('/years/{yearId}/users/{userId}', { params: byUser(yearId, userId) }));
      return null;
    },
    onSuccess: (row) => {
      if (row) putRow(qc, yearId, row);
      return invalidateYear(qc, yearId);
    },
  });
}

export function useYearTeacherHistory(yearId: string, userId: string | null) {
  return useQuery({
    queryKey: keys.yearStaffHistory(yearId, userId ?? ''),
    queryFn: () => unwrap(api.GET('/years/{yearId}/users/{userId}/history', { params: byUser(yearId, userId!) })),
    enabled: !!userId,
  });
}
