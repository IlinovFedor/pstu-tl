// Экран «Преподаватели»: сводная ведомость ППС и записи преподавателя.
// Ключи начинаются с ['years', yearId], поэтому их обновляет invalidateYear после любой правки.
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../client';
import { seedRecords } from './records';

export function useYearCalculations(yearId: string) {
  return useQuery({
    queryKey: ['years', yearId, 'calculations'],
    queryFn: () => unwrap(api.GET('/years/{yearId}/calculations', { params: { path: { yearId } } })),
  });
}

/** Калькуляция и записи преподавателя; userId — id пользователя (параметр маршрута teacherId) */
export function useTeacherCalculations(yearId: string, userId: string) {
  const qc = useQueryClient();
  return useQuery({
    queryKey: ['years', yearId, 'calculations', userId],
    queryFn: async () => {
      const res = await unwrap(
        api.GET('/years/{yearId}/calculations/{userId}', { params: { path: { yearId, userId } } }),
      );
      seedRecords(qc, yearId, res.records);
      return res;
    },
  });
}
