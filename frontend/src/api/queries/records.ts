// Записи: правка, создание, удаление, массовая правка, история. Общие для «Дисциплин» и «Преподавателей».
import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../client';
import type { RecordRequest, RecordResponse } from '../types';
import { invalidateYear, keys } from './keys';

/** RecordResponse → RecordRequest: запись отправляется целиком (PUT /records/{id}) */
export function toRecordRequest(r: RecordResponse): RecordRequest {
  return {
    term: r.term,
    disciplineId: r.discipline.id,
    groups: r.groups.map((g) => g.group.id),
    subgroup: r.subgroup,
    students: r.students,
    recordType: r.recordType,
    hours: r.hours,
    stream: r.stream,
    classroomId: r.classroom?.id ?? null,
    requirements: [...r.requirements],
    comment: r.comment,
    beforeWeek1: r.beforeWeek1,
    beforeWeek2: r.beforeWeek2,
    afterWeek1: r.afterWeek1,
    afterWeek2: r.afterWeek2,
    teachers: r.teachers.map((t) => ({ teacherId: t.teacherId, hours: t.hours, isExtra: t.isExtra })),
    flagged: r.flagged,
  };
}

/** Пустая запись для формы создания */
export function emptyRecordRequest(disciplineId: string): RecordRequest {
  return {
    term: 1,
    disciplineId,
    groups: [],
    subgroup: 0,
    students: 0,
    recordType: 'lecture',
    hours: 0,
    stream: null,
    classroomId: null,
    requirements: [],
    comment: '',
    beforeWeek1: 0,
    beforeWeek2: 0,
    afterWeek1: 0,
    afterWeek2: 0,
    teachers: [],
    flagged: false,
  };
}

/** Кладёт записи списка в кэш по одной — их читают автосохранения. Зовите из queryFn любого списка записей */
export function seedRecords(qc: QueryClient, yearId: string, records: RecordResponse[]) {
  for (const r of records) qc.setQueryData(keys.record(yearId, r.id), r);
}

/** Подменяет запись во всех закэшированных ответах года вида `{ records: RecordResponse[] }` */
function patchRecordInLists(qc: QueryClient, yearId: string, rec: RecordResponse) {
  qc.setQueryData(keys.record(yearId, rec.id), rec);
  qc.setQueriesData<unknown>({ queryKey: ['years', yearId] }, (data: unknown) => {
    if (!data || typeof data !== 'object' || !('records' in data) || !Array.isArray(data.records)) return data;
    const list = data.records as RecordResponse[];
    if (!list.some((r) => r.id === rec.id)) return data;
    return { ...data, records: list.map((r) => (r.id === rec.id ? rec : r)) };
  });
}

export type RecordPatch = { recordId: string; patch: (r: RecordRequest) => RecordRequest };

/**
 * Автосохранение записи. Правки идут по очереди (scope), и каждая строится от последнего ответа сервера,
 * поэтому быстрые правки соседних полей не затирают друг друга.
 */
export function useUpdateRecord(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    scope: { id: 'record-update' },
    mutationFn: async ({ recordId, patch }: RecordPatch) => {
      const base = qc.getQueryData<RecordResponse>(keys.record(yearId, recordId));
      if (!base) throw new Error('Запись не загружена');
      return unwrap(api.PUT('/records/{recordId}', { params: { path: { recordId } }, body: patch(toRecordRequest(base)) }));
    },
    onSuccess: (rec) => {
      patchRecordInLists(qc, yearId, rec);
      return invalidateYear(qc, yearId);
    },
  });
}

export function useCreateRecord(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: RecordRequest) => unwrap(api.POST('/years/{yearId}/records', { params: { path: { yearId } }, body })),
    onSuccess: (rec) => {
      qc.setQueryData(keys.record(yearId, rec.id), rec);
      return invalidateYear(qc, yearId);
    },
  });
}

/** Правка плана записи из формы: тело целиком из формы */
export function useReplaceRecord(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    scope: { id: 'record-update' },
    mutationFn: ({ recordId, body }: { recordId: string; body: RecordRequest }) =>
      unwrap(api.PUT('/records/{recordId}', { params: { path: { recordId } }, body })),
    onSuccess: (rec) => {
      patchRecordInLists(qc, yearId, rec);
      return invalidateYear(qc, yearId);
    },
  });
}

export function useDeleteRecord(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (recordId: string) => unwrap(api.DELETE('/records/{recordId}', { params: { path: { recordId } } })),
    onSuccess: () => invalidateYear(qc, yearId),
  });
}

export function useRestoreRecord(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (recordId: string) =>
      unwrap(api.POST('/records/{recordId}/restore', { params: { path: { recordId } } })),
    onSuccess: (rec) => {
      patchRecordInLists(qc, yearId, rec);
      return invalidateYear(qc, yearId);
    },
  });
}

export type BatchEdit = {
  recordIds: string[];
  assignTeacherId?: string;
  assignIsExtra?: boolean;
  clearTeachers?: boolean;
  setFlagged?: boolean;
};

/** Массовая правка: одна операция batchEdit; `logSet: null` — ничего не изменилось */
export function useBatchRecords(yearId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: BatchEdit) => unwrap(api.PUT('/records/batch', { body })),
    onSuccess: () => invalidateYear(qc, yearId),
  });
}

export function useRecordHistory(yearId: string, recordId: string | null) {
  return useQuery({
    queryKey: keys.recordHistory(yearId, recordId ?? ''),
    queryFn: () => unwrap(api.GET('/records/{recordId}/history', { params: { path: { recordId: recordId! } } })),
    enabled: !!recordId,
  });
}
