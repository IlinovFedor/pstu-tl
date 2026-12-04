// Экран «Преподаватели»: сводная ведомость ППС и записи преподавателя.
// Ключи начинаются с ['years', yearId], поэтому их обновляет invalidateYear после любой правки.
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../client';
import { seedRecords } from './records';

export function useYearTeachers(yearId: string) {
  return useQuery({
    queryKey: ['years', yearId, 'teachers'],
    queryFn: () => unwrap(api.GET('/years/{yearId}/teachers', { params: { path: { yearId } } })),
  });
}

export function useTeacherRecords(yearId: string, teacherId: string) {
  const qc = useQueryClient();
  return useQuery({
    queryKey: ['years', yearId, 'teachers', teacherId],
    queryFn: async () => {
      const res = await unwrap(
        api.GET('/years/{yearId}/teachers/{teacherId}', { params: { path: { yearId, teacherId } } }),
      );
      seedRecords(qc, yearId, res.records);
      return res;
    },
  });
}
