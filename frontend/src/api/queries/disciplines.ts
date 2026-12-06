// Экран «Дисциплины»: список дисциплин года и записи дисциплины.
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../client';
import { keys } from './keys';
import { seedRecords } from './records';

/** showDeleted — и дисциплины, у которых в году остались только удалённые записи без распределения */
export function useYearDisciplines(yearId: string, showDeleted: boolean) {
  return useQuery({
    queryKey: keys.yearDisciplines(yearId, showDeleted),
    queryFn: () => unwrap(api.GET('/years/{yearId}/disciplines', { params: { path: { yearId }, query: { showDeleted } } })),
    placeholderData: (prev) => prev,
  });
}

/** showDeleted — и удалённые записи без распределения (удалённые с распределением отдаются всегда) */
export function useDisciplineRecords(yearId: string, disciplineId: string | undefined, showDeleted: boolean) {
  const qc = useQueryClient();
  return useQuery({
    queryKey: keys.disciplineRecords(yearId, disciplineId ?? '', showDeleted),
    queryFn: async () => {
      const res = await unwrap(
        api.GET('/years/{yearId}/disciplines/{disciplineId}', {
          params: { path: { yearId, disciplineId: disciplineId! }, query: { showDeleted } },
        }),
      );
      seedRecords(qc, yearId, res.records);
      return res;
    },
    enabled: !!disciplineId,
    placeholderData: (prev) => (prev && prev.discipline.id === disciplineId ? prev : undefined),
  });
}
